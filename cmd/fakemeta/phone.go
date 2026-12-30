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
// between the two browsers, as it goes between the agent and Meta in production.

// cannedOffer is the offer of a call started with curl (no browser): it rings and can be
// missed or rejected, but carries no media.
const cannedOffer = "v=0\r\no=- 0 0 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\nc=IN IP4 0.0.0.0\r\na=rtpmap:111 opus/48000/2\r\na=sendrecv\r\n"

type phoneCall struct {
	ID, From, Name string
	State          string // ringing, answered, rejected, ended
	Answer         string
	AnsweredAt     time.Time
}

type phone struct {
	mu    sync.Mutex
	calls map[string]*phoneCall
}

func (f *fake) mountPhone(mux *http.ServeMux) {
	f.phone = &phone{calls: map[string]*phoneCall{}}
	f.meta.OnCallAction(f.callAction)
	mux.HandleFunc("GET /phone", f.phonePage)
	mux.HandleFunc("POST /_fake/call", f.startCall)
	mux.HandleFunc("GET /_fake/call/{id}", f.callState)
	mux.HandleFunc("POST /_fake/call/{id}/hangup", f.hangUp)
}

// callAction follows what omni does with a call: answer, reject or hang up.
func (f *fake) callAction(a whatsapptest.CallAction) {
	f.phone.mu.Lock()
	defer f.phone.mu.Unlock()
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
		call = whatsapptest.Call{ID: c.ID, From: c.From, Name: c.Name, Event: "terminate", Status: "COMPLETED"}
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
  if (s.state === 'answered' && !pc.remoteDescription) {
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
$('call').onclick = call; $('hang').onclick = hang;
</script></body></html>`
