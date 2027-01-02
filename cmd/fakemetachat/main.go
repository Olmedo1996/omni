// Command fakemetachat serves a fake of Meta's Messenger and Instagram APIs for local trials
// (spec 0051 §13), so both channels can be tried without a Meta app. Point omni at it with
//
//	MESSENGER_ENABLED=true INSTAGRAM_ENABLED=true
//	META_GRAPH_BASE_URL=http://127.0.0.1:9094 INSTAGRAM_GRAPH_BASE_URL=http://127.0.0.1:9094
//
// create a Messenger or Instagram inbox with the values it prints, then:
//
//	curl -X POST localhost:9094/_fake/webhook -d '{"channel":"messenger","url":"<webhook URL of the inbox>"}'
//	curl -X POST localhost:9094/_fake/inbound -d '{"channel":"messenger","from":"7100000001","text":"Hola"}'
//	curl -X POST localhost:9094/_fake/inbound -d '{"channel":"instagram","from":"7200000001","file":"image"}'
//	curl -X POST localhost:9094/_fake/echo -d '{"channel":"messenger","to":"7100000001","text":"Desde el celular"}'
//	curl -X POST localhost:9094/_fake/delete -d '{"channel":"messenger","from":"7100000001","mid":"<mid>"}'
//	curl -X POST localhost:9094/_fake/read -d '{"from":"7100000001"}'
//	curl -X POST localhost:9094/_fake/comment -d '{"channel":"messenger","from":"7100000001","text":"¿Precio?"}'
//	curl localhost:9094/_fake/sent
//	curl localhost:9094/_fake/comments
//
// Every message omni sends is echoed back, and in Messenger answered with a delivery webhook. Never point a
// production omni at it: the config refuses these base URLs in production.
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

	"github.com/Olmedo1996/omni/internal/modules/channels/meta/metatest"
	"github.com/Olmedo1996/omni/internal/modules/channels/samplefiles"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9094", "address to listen on")
	secret := flag.String("app-secret", "devfakemetachatappsecret01", "App Secret that signs the webhooks (16 to 128 letters and digits)")
	pageToken := flag.String("page-token", "EAAdevfakemessengerpagetoken01", "page access token the fake accepts")
	igToken := flag.String("instagram-token", "IGQdevfakeinstagramtoken000001", "Instagram access token the fake accepts")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	page := metatest.Account{ID: "100000000000001", Name: "Tienda de prueba", Token: *pageToken}
	ig := metatest.Account{ID: "178400000000001", Instagram: true, Name: "Tienda de prueba", Username: "tienda.prueba",
		Token: *igToken}
	f := &fake{meta: metatest.New(page, ig), accounts: map[string]metatest.Account{"messenger": page, "instagram": ig},
		secret: *secret, base: "http://" + *addr, hooks: map[string]string{}, log: log}
	for _, p := range []metatest.Person{{ID: "7100000001", FirstName: "Ana", LastName: "Ruiz"},
		{ID: "7200000001", FirstName: "Luis", LastName: "Paz", Username: "luis.paz"}} {
		f.meta.AddPerson(p)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /_fake/webhook", f.setWebhook)
	mux.HandleFunc("POST /_fake/inbound", f.inbound)
	mux.HandleFunc("POST /_fake/echo", f.echo)
	mux.HandleFunc("POST /_fake/delete", f.remove)
	mux.HandleFunc("POST /_fake/read", f.read)
	mux.HandleFunc("GET /_fake/sent", f.sent)
	mux.HandleFunc("POST /_fake/comment", f.comment)
	mux.HandleFunc("GET /_fake/comments", f.commentActions)
	mux.Handle("/", f.meta)
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	fmt.Printf(`Fake Meta (Messenger and Instagram) on http://%s
Messenger inbox: page ID %s · access token %s · App Secret %s
Instagram inbox: account ID %s · access token %s · App Secret %s
Contacts: Ana Ruiz (7100000001, Messenger) and Luis Paz (7200000001, Instagram).
`, *addr, page.ID, page.Token, *secret, ig.ID, ig.Token, *secret)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go f.deliveries(ctx)
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
	}()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("fakemetachat stopped", "err", err)
		os.Exit(1)
	}
}

type fake struct {
	meta     *metatest.Meta
	accounts map[string]metatest.Account
	secret   string
	base     string
	log      *slog.Logger
	mu       sync.Mutex
	hooks    map[string]string
	seq      atomic.Int64
	files    atomic.Int64
}

func (f *fake) hook(channel string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hooks[channel]
}

func (f *fake) setWebhook(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Channel string `json:"channel"`
		URL     string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.URL == "" || f.accounts[b.Channel].ID == "" {
		http.Error(w, `send {"channel": "messenger" or "instagram", "url": "<webhook URL of the inbox>"}`, http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.hooks[b.Channel] = b.URL
	f.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (f *fake) post(ctx context.Context, channel string, body []byte) (int, error) {
	url := f.hook(channel)
	if url == "" {
		return 0, errors.New("set the webhook URL first with POST /_fake/webhook")
	}
	resp, err := metatest.Post(ctx, url, f.secret, body)
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

// inbound posts a signed message webhook to omni, as if the contact wrote.
func (f *fake) inbound(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Channel string `json:"channel"`
		From    string `json:"from"`
		Text    string `json:"text"`
		// File sends a sample file: image, document or audio.
		File string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.From == "" || f.accounts[b.Channel].ID == "" {
		http.Error(w, `send {"channel": "messenger", "from": "7100000001", "text": "Hola"}`, http.StatusBadRequest)
		return
	}
	msg := metatest.Message{From: b.From, MID: "m_in_" + strconv.FormatInt(f.seq.Add(1), 10) + "_" + strconv.FormatInt(time.Now().UnixNano(), 36),
		Text: b.Text, At: time.Now()}
	if b.File != "" {
		sample, ok := samplefiles.For(b.File)
		if !ok {
			http.Error(w, `file is one of image, document, audio`, http.StatusBadRequest)
			return
		}
		name := strconv.FormatInt(f.files.Add(1), 10) + "-" + sample.Filename
		f.meta.AddFile(name, sample.Body)
		msg.FileURL, msg.FileType = f.base+"/files/"+name, map[string]string{"image": "image", "audio": "audio"}[b.File]
		if msg.FileType == "" {
			msg.FileType = "file"
		}
	}
	code, err := f.post(r.Context(), b.Channel, metatest.Inbound(f.accounts[b.Channel], msg))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"mid": msg.MID, "omni_status": code})
}

// echo posts the echo of a message the team wrote in Meta's own app, outside omni (spec 0051
// §5.4). Omni waits two minutes for it in case it is the copy of a send of its own, so the
// fake dates it three minutes back to show it at once.
func (f *fake) echo(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Channel string `json:"channel"`
		To      string `json:"to"`
		Text    string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.To == "" || b.Text == "" || f.accounts[b.Channel].ID == "" {
		http.Error(w, `send {"channel": "messenger", "to": "7100000001", "text": "Hola desde el celular"}`, http.StatusBadRequest)
		return
	}
	mid := "m_app_" + strconv.FormatInt(f.seq.Add(1), 10) + "_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	code, err := f.post(r.Context(), b.Channel, metatest.Echo(f.accounts[b.Channel], b.To, mid, b.Text, "", time.Now().Add(-3*time.Minute)))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"mid": mid, "omni_status": code})
}

// remove posts the webhook of a contact deleting one of their messages.
func (f *fake) remove(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Channel string `json:"channel"`
		From    string `json:"from"`
		MID     string `json:"mid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.From == "" || b.MID == "" || f.accounts[b.Channel].ID == "" {
		http.Error(w, `send {"channel": "messenger", "from": "7100000001", "mid": "<mid that /_fake/inbound returned>"}`, http.StatusBadRequest)
		return
	}
	code, err := f.post(r.Context(), b.Channel, metatest.Deleted(f.accounts[b.Channel], b.From, b.MID))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"omni_status": code})
}

// read posts Messenger's read webhook: the contact read everything up to now (spec 0081).
func (f *fake) read(w http.ResponseWriter, r *http.Request) {
	var b struct {
		From string `json:"from"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.From == "" {
		http.Error(w, `send {"from": "7100000001"}`, http.StatusBadRequest)
		return
	}
	code, err := f.post(r.Context(), "messenger", metatest.ReadUpTo(f.accounts["messenger"], b.From, time.Now()))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"omni_status": code})
}

// comment posts the webhook of a public comment on a post of the page or account (spec 0061).
func (f *fake) comment(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Channel string `json:"channel"`
		From    string `json:"from"`
		Text    string `json:"text"`
		Post    string `json:"post"`
		// Parent is the comment this one answers, if any.
		Parent string `json:"parent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.From == "" || b.Text == "" || f.accounts[b.Channel].ID == "" {
		http.Error(w, `send {"channel": "messenger", "from": "7100000001", "text": "¿Precio?"}`, http.StatusBadRequest)
		return
	}
	acc := f.accounts[b.Channel]
	n := strconv.FormatInt(f.seq.Add(1)+100000, 10)
	post := b.Post
	if post == "" {
		post = acc.ID + "_" + "200000000001"
		if acc.Instagram {
			post = "180000000000001"
		}
	}
	id := n + strconv.FormatInt(time.Now().Unix()%100000, 10)
	if !acc.Instagram {
		id = acc.ID + "_" + id
	}
	name := map[string]string{"7100000001": "Ana Ruiz", "7200000001": "luis.paz"}[b.From]
	c := metatest.Comment{ID: id, PostID: post, From: b.From, Name: name, Text: b.Text, ParentID: b.Parent}
	code, err := f.post(r.Context(), b.Channel, f.meta.CommentInbound(acc, c))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"comment_id": id, "omni_status": code})
}

// commentActions lists the public replies, private replies and hides omni made.
func (f *fake) commentActions(w http.ResponseWriter, _ *http.Request) {
	a := f.meta.CommentActions()
	if a == nil {
		a = []metatest.CommentAction{}
	}
	writeJSON(w, a)
}

// sent lists what omni sent, as [] while nothing was sent yet.
func (f *fake) sent(w http.ResponseWriter, _ *http.Request) {
	sent := f.meta.Sent()
	if sent == nil {
		sent = []metatest.Sent{}
	}
	writeJSON(w, sent)
}

// deliveries answers each message omni sent with its echo and, in Messenger, a delivery report.
func (f *fake) deliveries(ctx context.Context) {
	done := 0
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		sent := f.meta.Sent()
		for ; done < len(sent); done++ {
			s := sent[done]
			channel := "messenger"
			if s.AccountID == f.accounts["instagram"].ID {
				channel = "instagram"
			}
			// Meta echoes every message back, with the metadata omni sent (spec 0051 §5.4).
			if _, err := f.post(ctx, channel, metatest.Echo(f.accounts[channel], s.To, s.ID, s.Text, s.Metadata, time.Now())); err != nil {
				f.log.Warn("echo not sent", "err", err)
			}
			if channel != "messenger" {
				continue
			}
			if _, err := f.post(ctx, "messenger", metatest.Delivered(f.accounts["messenger"], s.To, s.ID)); err != nil {
				f.log.Warn("delivery report not sent", "err", err)
			}
		}
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
