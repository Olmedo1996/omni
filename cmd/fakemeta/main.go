// Command fakemeta serves a fake of Meta's WhatsApp Cloud API for local trials (spec 0020 §11),
// so the whole WhatsApp flow can be tried without a Meta account. Point omni at it with
// WHATSAPP_ENABLED=true and WHATSAPP_GRAPH_BASE_URL=http://127.0.0.1:9099, create a WhatsApp
// inbox with the values it prints, then:
//
//	curl -X POST localhost:9099/_fake/webhook -d '{"url":"<webhook URL of the inbox>"}'
//	curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","text":"Hola"}'
//	curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","file":"image","caption":"la factura"}'
//	curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","file":"document"}'   # also audio, archive
//	curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","latitude":-34.6037,"longitude":-58.3816,"place":"Obelisco","address":"Av. 9 de Julio"}'
//	curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","react_to":"<wamid>","emoji":"👍"}'   # "" removes it
//	curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","text":"esa","reply_to":"<wamid>"}'  # answers a message
//	curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","tap":"<wamid>","option":2}'   # taps option 2 of a message with options
//	curl -X POST localhost:9099/_fake/call -d '{"from":"5491155550000","name":"Beto"}'   # a WhatsApp call rings (spec 0069)
//	curl -X POST localhost:9099/_fake/call/<call_id>/hangup                                # the customer hangs up
//	open http://127.0.0.1:9099/phone                                                         # a test phone that calls with audio
//	                                                                                         # it also rings when an agent calls, and answers the request to call
//	curl localhost:9099/_fake/sent
//	curl -X POST localhost:9099/_fake/token -d '{"ok":false}'   # the token "expires"
//	curl -X POST localhost:9099/_fake/health -d '{"quality":"RED"}'          # quality drops
//	curl -X POST localhost:9099/_fake/health -d '{"status":"RESTRICTED"}'    # number restricted
//	curl -X POST localhost:9099/_fake/health -d '{"token_expires_in_hours":48}' # token expiring
//
// Every message omni sends is answered with delivered and then read webhooks. Never point a
// production omni at it: the config refuses a non-https Graph URL in production.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/channels/samplefiles"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9099", "address to listen on")
	token := flag.String("token", "EAAdevfakemetaaccesstoken0001", "access token the fake accepts (20 or more characters, no spaces)")
	secret := flag.String("app-secret", "devfakemetaappsecret0001", "App Secret that signs the webhooks (16 to 128 letters and digits)")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	number := whatsapptest.Number{
		PhoneNumberID:      "100000000000001",
		BusinessAccountID:  "200000000000001",
		DisplayPhoneNumber: "+1 555 010 0001",
		VerifiedName:       "Omni Dev",
	}
	f := &fake{
		meta:   whatsapptest.New([]string{*token}, number),
		number: number,
		token:  *token,
		secret: *secret,
		client: &http.Client{Timeout: 10 * time.Second},
		log:    log,
	}
	f.meta.SetTemplates(
		whatsapptest.Template{Name: "hello_world", Language: "en_US", Category: "UTILITY",
			Body: "Hello World! Welcome to the WhatsApp Cloud API."},
		whatsapptest.Template{Name: "order_ready", Language: "es", Category: "UTILITY",
			Body: "Hola {{1}}, tu pedido {{2}} está listo."},
		whatsapptest.Template{Name: "appointment_reminder", Language: "es", Category: "UTILITY", Named: true,
			Body: "Hola {{name}}, te esperamos el {{date}}."},
	)
	f.meta.BeforeSendAnswer(func(_, wamid string) { go f.acknowledge(wamid) })

	mux := http.NewServeMux()
	mux.HandleFunc("POST /_fake/webhook", f.setWebhook)
	mux.HandleFunc("POST /_fake/inbound", f.inbound)
	mux.HandleFunc("POST /_fake/token", f.setToken)
	mux.HandleFunc("GET /_fake/sent", f.sent)
	mux.HandleFunc("POST /_fake/health", f.setHealth)
	f.mountPhone(mux) // spec 0069: the test phone at /phone
	mux.Handle("/", f.meta)

	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf(`fake Meta on http://%s
  WHATSAPP_ENABLED=true WHATSAPP_GRAPH_BASE_URL=http://%s
  Inbox fields: phone_number_id=%s business_account_id=%s access_token=%s app_secret=%s
`, *addr, *addr, number.PhoneNumberID, number.BusinessAccountID, *token, *secret)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("fakemeta stopped", "err", err)
		os.Exit(1)
	}
}

type fake struct {
	meta    *whatsapptest.Meta
	number  whatsapptest.Number
	token   string
	secret  string
	client  *http.Client
	log     *slog.Logger
	mu      sync.Mutex
	webhook string
	seq     atomic.Int64
	phone   *phone
}

func (f *fake) webhookURL() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.webhook
}

func (f *fake) setWebhook(w http.ResponseWriter, r *http.Request) {
	var b struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.URL == "" {
		http.Error(w, `send {"url": "<webhook URL of the inbox>"}`, http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.webhook = b.URL
	f.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (f *fake) setToken(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Token string `json:"token"`
		OK    bool   `json:"ok"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		http.Error(w, `send {"ok": false} or {"token": "EAAdevfakemetaaccesstoken0002", "ok": true}`, http.StatusBadRequest)
		return
	}
	if b.Token == "" {
		b.Token = f.token
	}
	f.meta.AcceptToken(b.Token, b.OK)
	w.WriteHeader(http.StatusNoContent)
}

// setHealth changes what Meta reports of the number and the token, to try the connection
// health (spec 0023). {} puts everything back (CONNECTED, GREEN, a token that never expires).
func (f *fake) setHealth(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Status       string `json:"status"`
		Quality      string `json:"quality"`
		ExpiresHours int    `json:"token_expires_in_hours"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.ExpiresHours < 0 {
		http.Error(w, `send {"quality": "RED"}, {"status": "RESTRICTED"}, {"token_expires_in_hours": 48} or {}`,
			http.StatusBadRequest)
		return
	}
	f.meta.SetHealth(f.number.PhoneNumberID, whatsapptest.NumberHealth{Status: b.Status, Quality: b.Quality})
	var exp time.Time
	if b.ExpiresHours > 0 {
		exp = time.Now().Add(time.Duration(b.ExpiresHours) * time.Hour)
	}
	f.meta.SetTokenExpiry(f.token, exp)
	w.WriteHeader(http.StatusNoContent)
}

// inbound posts a signed message webhook to omni, as if the contact wrote.
func (f *fake) inbound(w http.ResponseWriter, r *http.Request) {
	var b struct {
		From    string `json:"from"`
		Name    string `json:"name"`
		Text    string `json:"text"`
		Type    string `json:"type"`
		Caption string `json:"caption"`
		// File sends a sample file: image, document, audio or archive.
		File      string   `json:"file"`
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
		Place     string   `json:"place"`
		Address   string   `json:"address"`
		// ReactTo and Emoji send a reaction to a message (spec 0045); an empty Emoji removes it.
		ReactTo string `json:"react_to"`
		Emoji   string `json:"emoji"`
		// ReplyTo is the wamid the contact answers (spec 0055).
		ReplyTo string `json:"reply_to"`
		// Tap and Option tap an option (1 to 10) of a message with options omni sent (spec 0062).
		Tap    string `json:"tap"`
		Option int    `json:"option"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.From == "" {
		http.Error(w, `send {"from": "5491155550000", "name": "Beto", "text": "Hola"}`, http.StatusBadRequest)
		return
	}
	n := f.seq.Add(1)
	wamid := "wamid.IN" + strconv.FormatInt(n, 10) + "." + strconv.FormatInt(time.Now().UnixNano(), 36)
	in := whatsapptest.Inbound{WAMID: wamid, From: b.From, Name: b.Name, Text: b.Text, Type: b.Type, Caption: b.Caption, At: time.Now(), ReplyTo: b.ReplyTo}
	if b.File != "" {
		sample, ok := samplefiles.For(b.File)
		if !ok {
			http.Error(w, `file is one of image, document, audio, archive`, http.StatusBadRequest)
			return
		}
		in.MediaID = strconv.FormatInt(700000+n, 10)
		in.MimeType = sample.MimeType
		switch b.File {
		case samplefiles.Image, samplefiles.Audio:
			in.Type = b.File
		default:
			in.Type, in.Filename = "document", sample.Filename
		}
		f.meta.AddMedia(whatsapptest.Media{ID: in.MediaID, MimeType: sample.MimeType, Filename: sample.Filename, Body: sample.Body})
	}
	if b.Latitude != nil && b.Longitude != nil {
		in.Type, in.Latitude, in.Longitude, in.Place, in.Address = "location", *b.Latitude, *b.Longitude, b.Place, b.Address
	}
	if b.ReactTo != "" {
		in.Type, in.ReactTo, in.Text = "reaction", b.ReactTo, b.Emoji
	}
	if b.Tap != "" {
		choice, list, ok := f.choice(b.Tap, b.Option)
		if !ok {
			http.Error(w, `tap is the wamid of a message with options in /_fake/sent, option its number (1 to 10)`, http.StatusBadRequest)
			return
		}
		in.Type, in.Choice, in.Text, in.FromList, in.ReplyTo = "interactive", choice.ID, choice.Title, list, b.Tap
	}
	body := whatsapptest.Webhook(f.number, []whatsapptest.Inbound{in}, nil)
	status, err := f.post(r.Context(), body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"wamid": wamid, "omni_status": status})
}

// choice finds option n of a message with options omni sent, and whether it went as a list.
func (f *fake) choice(wamid string, n int) (whatsapptest.Choice, bool, bool) {
	for _, s := range f.meta.Sent() {
		if s.ID == wamid && n >= 1 && n <= len(s.Choices) {
			return s.Choices[n-1], s.Interactive == "list", true
		}
	}
	return whatsapptest.Choice{}, false, false
}

func (f *fake) sent(w http.ResponseWriter, _ *http.Request) {
	// Always a JSON list, [] before the first send: a null breaks whoever polls it.
	sent := f.meta.Sent()
	if sent == nil {
		sent = []whatsapptest.Sent{}
	}
	writeJSON(w, sent)
}

// acknowledge answers a message omni sent with delivered, then read, as a phone would.
func (f *fake) acknowledge(wamid string) {
	for _, state := range []string{"delivered", "read"} {
		time.Sleep(time.Second)
		var to string
		for _, s := range f.meta.Sent() {
			if s.ID == wamid {
				to = s.To
			}
		}
		if to == "" {
			return // refused: nothing was sent
		}
		body := whatsapptest.Webhook(f.number, nil, []whatsapptest.Status{{WAMID: wamid, State: state, To: to, At: time.Now()}})
		if _, err := f.post(context.Background(), body); err != nil {
			f.log.Warn("status webhook not delivered", "state", state, "err", err)
			return
		}
	}
}

func (f *fake) post(ctx context.Context, body []byte) (int, error) {
	url := f.webhookURL()
	if url == "" {
		return 0, errors.New(`no webhook yet: POST /_fake/webhook {"url": "<webhook URL of the inbox>"}`)
	}
	return whatsapptest.Post(ctx, f.client, url, f.secret, body)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
