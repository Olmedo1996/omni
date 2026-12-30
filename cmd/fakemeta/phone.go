package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
)

// The test phone (spec 0069): a page that calls the business's WhatsApp number from the
// browser, with WebRTC, as a customer would. omni's panel answers it; the media goes straight
// between the two browsers, as it goes between the agent and Meta in production. The phone
// also rings when an agent calls the customer, and answers omni's request to call them.

// cannedOffer is the offer of a call started with curl (no browser): it rings and can be
// missed or rejected, but carries no media.
const cannedOffer = "v=0\r\no=- 0 0 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\nc=IN IP4 0.0.0.0\r\na=rtpmap:111 opus/48000/2\r\na=sendrecv\r\n"

type phoneCall struct {
	ID, From, Name string
	State          string // ringing, answered, rejected, ended
	Answer         string
	AnsweredAt     time.Time
	// Outbound is a call the business started: Offer is omni's offer, From the customer.
	Outbound bool
	Offer    string
}

type phone struct {
	mu    sync.Mutex
	calls map[string]*phoneCall
	// answered are the permission requests the phone already answered, by wamid.
	answered map[string]bool
}

func (f *fake) mountPhone(mux *http.ServeMux) {
	f.phone = &phone{calls: map[string]*phoneCall{}, answered: map[string]bool{}}
	f.meta.OnCallAction(f.callAction)
	mux.HandleFunc("GET /phone", f.phonePage)
	mux.HandleFunc("POST /_fake/call", f.startCall)
	mux.HandleFunc("GET /_fake/call/{id}", f.callState)
	mux.HandleFunc("POST /_fake/call/{id}/hangup", f.hangUp)
	mux.HandleFunc("POST /_fake/call/{id}/answer", f.answerCall)
	mux.HandleFunc("POST /_fake/call/{id}/reject", f.rejectCall)
	mux.HandleFunc("GET /_fake/phone/{number}", f.phoneInbox)
	mux.HandleFunc("POST /_fake/permission", f.answerPermission)
}

// callAction follows what omni does with a call: answer, reject or hang up.
func (f *fake) callAction(a whatsapptest.CallAction) {
	f.phone.mu.Lock()
	defer f.phone.mu.Unlock()
	if a.Action == "connect" {
		// An agent calls the customer: the phone rings, and Meta tells omni so.
		f.phone.calls[a.CallID] = &phoneCall{ID: a.CallID, From: a.To, State: "ringing", Outbound: true, Offer: a.SDP}
		go func() {
			time.Sleep(time.Second) // omni records the call once Meta answered its request
			if _, err := f.post(context.Background(), whatsapptest.CallStatusWebhook(f.number, a.CallID, a.To, "RINGING", time.Now())); err != nil {
				f.log.Warn("fakemeta: ringing state not delivered", "err", err)
			}
		}()
		return
	}
	c, ok := f.phone.calls[a.CallID]
	if !ok {
		return
	}
	switch a.Action {
	case "pre_accept":
		c.Answer = a.SDP
	case "accept":
		c.Answer, c.State, c.AnsweredAt = a.SDP, "answered", time.Now()
	case "reject":
		c.State = "rejected"
	case "terminate":
		c.State = "ended"
	}
}

// startCall rings the business: {"from": "...", "name": "...", "sdp": "<offer>"}. Without an
// sdp the call carries no media.
func (f *fake) startCall(w http.ResponseWriter, r *http.Request) {
	var b struct {
		From string `json:"from"`
		Name string `json:"name"`
		SDP  string `json:"sdp"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&b); err != nil {
		http.Error(w, `send {"from": "5491155550000", "name": "Beto"} (and "sdp" from a browser)`, http.StatusBadRequest)
		return
	}
	if b.From == "" {
		b.From = "5491155550000"
	}
	if b.Name == "" {
		b.Name = "Cliente de prueba"
	}
	if b.SDP == "" {
		b.SDP = cannedOffer
	}
	id := fmt.Sprintf("wacid.fake%06d", f.seq.Add(1))
	f.phone.mu.Lock()
	f.phone.calls[id] = &phoneCall{ID: id, From: b.From, Name: b.Name, State: "ringing"}
	f.phone.mu.Unlock()
	body := whatsapptest.CallWebhook(f.number, whatsapptest.Call{ID: id, From: b.From, Name: b.Name, Event: "connect", SDP: b.SDP})
	if !f.sendCall(r.Context(), w, body) {
		return
	}
	writeJSON(w, map[string]string{"call_id": id})
}

func (f *fake) callState(w http.ResponseWriter, r *http.Request) {
	f.phone.mu.Lock()
	c, ok := f.phone.calls[r.PathValue("id")]
	var out map[string]string
	if ok {
		out = map[string]string{"state": c.State, "answer": c.Answer}
	}
	f.phone.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, out)
}

// hangUp ends the call from the phone: Meta tells omni with a terminate.
func (f *fake) hangUp(w http.ResponseWriter, r *http.Request) {
	f.phone.mu.Lock()
	c, ok := f.phone.calls[r.PathValue("id")]
	var call whatsapptest.Call
	if ok {
		call = whatsapptest.Call{ID: c.ID, From: c.From, Name: c.Name, Outbound: c.Outbound, Event: "terminate", Status: "COMPLETED", At: time.Now()}
		if !c.AnsweredAt.IsZero() {
			call.Start, call.End = c.AnsweredAt, time.Now()
			call.Duration = int(call.End.Sub(call.Start).Seconds())
		}
		c.State = "ended"
	}
	f.phone.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !f.sendCall(r.Context(), w, whatsapptest.CallWebhook(f.number, call)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// answerCall takes a call an agent made: {"sdp": "<answer>"}. Meta sends omni the answer,
// then that the customer took the call.
func (f *fake) answerCall(w http.ResponseWriter, r *http.Request) {
	var b struct {
		SDP string `json:"sdp"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&b); err != nil || b.SDP == "" {
		http.Error(w, `send {"sdp": "<answer>"}`, http.StatusBadRequest)
		return
	}
	f.phone.mu.Lock()
	c, ok := f.phone.calls[r.PathValue("id")]
	if ok && c.Outbound && c.State == "ringing" {
		c.State, c.AnsweredAt = "answered", time.Now()
	} else {
		ok = false
	}
	var to, id string
	if ok {
		to, id = c.From, c.ID
	}
	f.phone.mu.Unlock()
	if !ok {
		http.Error(w, "no call ringing with that id", http.StatusNotFound)
		return
	}
	if !f.sendCall(r.Context(), w, whatsapptest.CallWebhook(f.number, whatsapptest.Call{ID: id, From: to, Outbound: true, Event: "connect", SDP: b.SDP, At: time.Now()})) {
		return
	}
	if !f.sendCall(r.Context(), w, whatsapptest.CallStatusWebhook(f.number, id, to, "ACCEPTED", time.Now())) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// rejectCall turns down a call an agent made.
func (f *fake) rejectCall(w http.ResponseWriter, r *http.Request) {
	f.phone.mu.Lock()
	c, ok := f.phone.calls[r.PathValue("id")]
	ok = ok && c.Outbound && c.State == "ringing"
	var to, id string
	if ok {
		c.State, to, id = "rejected", c.From, c.ID
	}
	f.phone.mu.Unlock()
	if !ok {
		http.Error(w, "no call ringing with that id", http.StatusNotFound)
		return
	}
	if !f.sendCall(r.Context(), w, whatsapptest.CallStatusWebhook(f.number, id, to, "REJECTED", time.Now())) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// phoneInbox is what the phone of a number shows: the calls ringing from the business, the
// requests to call it it has not answered and its permission.
func (f *fake) phoneInbox(w http.ResponseWriter, r *http.Request) {
	number := r.PathValue("number")
	type ringing struct {
		ID    string `json:"id"`
		Offer string `json:"offer"`
	}
	type request struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	out := struct {
		Ringing    []ringing `json:"ringing"`
		Requests   []request `json:"requests"`
		Permission string    `json:"permission"`
	}{Ringing: []ringing{}, Requests: []request{}, Permission: f.meta.CallPermissionOf(number).Status}
	sent := f.meta.Sent()
	f.phone.mu.Lock()
	for _, c := range f.phone.calls {
		if c.Outbound && c.From == number && c.State == "ringing" {
			out.Ringing = append(out.Ringing, ringing{ID: c.ID, Offer: c.Offer})
		}
	}
	for _, s := range sent {
		if s.Interactive == "call_permission_request" && s.To == number && !f.phone.answered[s.ID] {
			out.Requests = append(out.Requests, request{ID: s.ID, Text: s.Text})
		}
	}
	f.phone.mu.Unlock()
	writeJSON(w, out)
}

// answerPermission answers omni's request to call: {"from", "request", "accept", "permanent"}.
func (f *fake) answerPermission(w http.ResponseWriter, r *http.Request) {
	var b struct {
		From      string `json:"from"`
		Request   string `json:"request"`
		Accept    bool   `json:"accept"`
		Permanent bool   `json:"permanent"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&b); err != nil || b.From == "" {
		http.Error(w, `send {"from": "5491155550000", "request": "<wamid>", "accept": true}`, http.StatusBadRequest)
		return
	}
	f.phone.mu.Lock()
	f.phone.answered[b.Request] = true
	f.phone.mu.Unlock()
	body := f.meta.PermissionReplyWebhook(f.number, whatsapptest.PermissionReply{
		WAMID: fmt.Sprintf("wamid.fakeperm%06d", f.seq.Add(1)), From: b.From, Name: "Cliente de prueba",
		Accept: b.Accept, Permanent: b.Permanent, Context: b.Request, At: time.Now(),
	})
	if !f.sendCall(r.Context(), w, body) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sendCall sends a signed call webhook to omni; false when it answered the request with an error.
func (f *fake) sendCall(ctx context.Context, w http.ResponseWriter, body []byte) bool {
	url := f.webhookURL()
	if url == "" {
		http.Error(w, "set the webhook first: POST /_fake/webhook", http.StatusConflict)
		return false
	}
	status, err := whatsapptest.Post(ctx, f.client, url, f.secret, body)
	if err != nil || status >= 300 {
		f.log.Warn("fakemeta: omni did not take the call webhook", "status", status, "err", err)
		http.Error(w, "omni did not take the webhook", http.StatusBadGateway)
		return false
	}
	return true
}

func (f *fake) phonePage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, strings.ReplaceAll(phoneHTML, "{{number}}", f.number.DisplayPhoneNumber))
}

const phoneHTML = `<!doctype html><html lang="es"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>Celular de prueba</title>
<style>body{font-family:system-ui,sans-serif;max-width:22rem;margin:2rem auto;padding:1rem;border:1px solid #ccc;border-radius:1.5rem;text-align:center}
button{font-size:1rem;padding:.6rem 1.2rem;margin:.3rem;border-radius:2rem;border:0;color:#fff}#call{background:#16a34a}#hang{background:#dc2626}
input{width:90%;padding:.4rem;margin:.2rem 0}</style></head>
<body><h1>Celular de prueba</h1><p>Llama al WhatsApp de la empresa ({{number}}) como lo haría un cliente.</p>
<label>Tu número <input id="from" value="5491155550000"></label><br><label>Tu nombre <input id="name" value="Cliente de prueba"></label>
<p id="state" data-state="idle">Listo para llamar</p>
<button id="call">Llamar</button> <button id="hang" disabled>Cortar</button>
<div id="incoming" hidden><p><strong>Te llama la empresa</strong></p>
<button id="take" style="background:#16a34a">Atender</button> <button id="refuse" style="background:#dc2626">Rechazar</button></div>
<div id="ask" hidden><p><strong>La empresa pide permiso para llamarte</strong></p><p id="asktext"></p>
<label><input type="checkbox" id="always" style="width:auto"> Siempre</label><br>
<button id="allow" style="background:#16a34a">Permitir</button> <button id="deny" style="background:#6b7280">No permitir</button></div>
<p id="perm" data-permission="no_permission"></p>
<audio id="remote" autoplay></audio>
<script>
const $ = (id) => document.getElementById(id);
let pc, stream, callId, timer;
function show(state, text) { $('state').dataset.state = state; $('state').textContent = text; }
async function call() {
  $('call').disabled = true;
  stream = await navigator.mediaDevices.getUserMedia({ audio: true });
  pc = new RTCPeerConnection();
  stream.getTracks().forEach((t) => pc.addTrack(t, stream));
  pc.ontrack = (e) => { $('remote').srcObject = e.streams[0]; };
  await pc.setLocalDescription(await pc.createOffer());
  await new Promise((done) => {
    if (pc.iceGatheringState === 'complete') return done();
    pc.onicegatheringstatechange = () => pc.iceGatheringState === 'complete' && done();
    setTimeout(done, 3000);
  });
  const res = await fetch('/_fake/call', { method: 'POST', body: JSON.stringify({ from: $('from').value, name: $('name').value, sdp: pc.localDescription.sdp }) });
  if (!res.ok) { show('error', await res.text()); $('call').disabled = false; return; }
  callId = (await res.json()).call_id;
  $('hang').disabled = false;
  show('ringing', 'Sonando…');
  timer = setInterval(poll, 500);
}
async function poll() {
  const s = await (await fetch('/_fake/call/' + callId)).json();
  if (s.state === 'answered' && pc && !pc.remoteDescription) {
    await pc.setRemoteDescription({ type: 'answer', sdp: s.answer });
    show('answered', 'En llamada');
  } else if (s.state === 'rejected') { finish('rejected', 'No contestaron'); }
  else if (s.state === 'ended') { finish('ended', 'Llamada terminada'); }
}
function finish(state, text) {
  clearInterval(timer);
  if (pc) pc.close();
  if (stream) stream.getTracks().forEach((t) => t.stop());
  pc = null; show(state, text);
  $('hang').disabled = true; $('call').disabled = false;
}
async function hang() {
  await fetch('/_fake/call/' + callId + '/hangup', { method: 'POST' });
  finish('ended', 'Llamada terminada');
}
let incoming, request, outbound = false;
async function inbox() {
  const res = await fetch('/_fake/phone/' + encodeURIComponent($('from').value));
  if (!res.ok) return;
  const s = await res.json();
  $('perm').dataset.permission = s.permission;
  $('perm').textContent = { no_permission: 'Sin permiso para que te llamen', temporary: 'La empresa puede llamarte por 7 días', permanent: 'La empresa puede llamarte siempre' }[s.permission] || '';
  request = s.requests[0];
  $('ask').hidden = !request;
  if (request) $('asktext').textContent = request.text || 'Podemos llamarte por WhatsApp?';
  if (!pc) { incoming = s.ringing[0]; $('incoming').hidden = !incoming; }
}
async function answerPermission(accept) {
  await fetch('/_fake/permission', { method: 'POST', body: JSON.stringify({ from: $('from').value, request: request.id, accept, permanent: $('always').checked }) });
  $('ask').hidden = true; inbox();
}
async function take() {
  const call = incoming; $('incoming').hidden = true;
  stream = await navigator.mediaDevices.getUserMedia({ audio: true });
  pc = new RTCPeerConnection();
  stream.getTracks().forEach((t) => pc.addTrack(t, stream));
  pc.ontrack = (e) => { $('remote').srcObject = e.streams[0]; };
  await pc.setRemoteDescription({ type: 'offer', sdp: call.offer });
  await pc.setLocalDescription(await pc.createAnswer());
  await new Promise((done) => {
    if (pc.iceGatheringState === 'complete') return done();
    pc.onicegatheringstatechange = () => pc.iceGatheringState === 'complete' && done();
    setTimeout(done, 3000);
  });
  const res = await fetch('/_fake/call/' + call.id + '/answer', { method: 'POST', body: JSON.stringify({ sdp: pc.localDescription.sdp }) });
  if (!res.ok) { finish('error', await res.text()); return; }
  callId = call.id; outbound = true;
  $('call').disabled = true; $('hang').disabled = false;
  show('answered', 'En llamada');
  timer = setInterval(poll, 500);
}
async function refuse() {
  $('incoming').hidden = true;
  await fetch('/_fake/call/' + incoming.id + '/reject', { method: 'POST' });
  show('rejected', 'Rechazaste la llamada');
}
$('call').onclick = call; $('hang').onclick = hang;
$('take').onclick = take; $('refuse').onclick = refuse;
$('allow').onclick = () => answerPermission(true); $('deny').onclick = () => answerPermission(false);
setInterval(inbox, 1000); inbox();
</script></body></html>`
