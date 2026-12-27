// Command faketelegram serves a fake of the Telegram Bot API for local trials (spec 0021 §11),
// so the whole Telegram flow can be tried without a bot. Point omni at it with
// TELEGRAM_ENABLED=true and TELEGRAM_API_BASE_URL=http://127.0.0.1:9098, create a Telegram
// inbox with the token it prints (omni registers its webhook on its own), then:
//
//	curl -X POST localhost:9098/_fake/inbound -d '{"from":5550001,"name":"Beto","text":"Hola"}'
//	curl -X POST localhost:9098/_fake/inbound -d '{"from":5550001,"file":"image","caption":"mirá"}'   # also document, audio, archive
//	curl -X POST localhost:9098/_fake/inbound -d '{"from":5550001,"latitude":-34.6037,"longitude":-58.3816,"place":"Obelisco"}'
//	curl localhost:9098/_fake/sent   # with each message's edited text and whether it was deleted
//	curl -X POST localhost:9098/_fake/edit -d '{"from":5550001,"message_id":3,"text":"Hola, perdón"}'   # the user edits
//	curl -X POST localhost:9098/_fake/refuse -d '{"refuse":true}'   # edits and deletions fail (too old)
//	curl -X POST localhost:9098/_fake/tap -d '{"from":5550001,"message_id":7,"option":2}'   # taps option 2 of a message with options
//	curl -X POST localhost:9098/_fake/token -d '{"ok":false}'   # the token is revoked
//	curl -X POST localhost:9098/_fake/webhook -d '{"moved":true}'   # someone moved the webhook
//	curl -X POST localhost:9098/_fake/webhook -d '{"errors":true}'  # deliveries are failing
//
// Never point a production omni at it: the config refuses TELEGRAM_API_BASE_URL in
// production.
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
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/channels/samplefiles"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
)

const botID = 7000000001

func main() {
	addr := flag.String("addr", "127.0.0.1:9098", "address to listen on")
	secret := flag.String("secret", "devfaketelegramtokensecret00000000001",
		"secret part of the bot token (30 to 64 letters, digits, _ or -)")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	token := telegramtest.Token(botID, *secret)
	f := &fake{
		tg:     telegramtest.New(telegramtest.Bot{ID: botID, Token: token, Username: "omni_dev_bot", FirstName: "Omni Dev"}),
		token:  token,
		client: &http.Client{Timeout: 10 * time.Second},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /_fake/inbound", f.inbound)
	mux.HandleFunc("POST /_fake/token", f.setToken)
	mux.HandleFunc("GET /_fake/sent", f.sent)
	mux.HandleFunc("POST /_fake/webhook", f.webhook)
	mux.HandleFunc("POST /_fake/edit", f.edit)
	mux.HandleFunc("POST /_fake/tap", f.tap)
	mux.HandleFunc("POST /_fake/refuse", f.refuse)
	mux.Handle("/", f.tg)

	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf(`fake Telegram on http://%s
  TELEGRAM_ENABLED=true TELEGRAM_API_BASE_URL=http://%s
  Inbox field: bot_token=%s (bot @omni_dev_bot)
`, *addr, *addr, token)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("faketelegram stopped", "err", err)
		os.Exit(1)
	}
}

type fake struct {
	seq    atomic.Int64
	tg     *telegramtest.Telegram
	token  string
	client *http.Client
}

// inbound delivers a private message to the webhook omni registered, as if the user wrote
// to the bot.
func (f *fake) inbound(w http.ResponseWriter, r *http.Request) {
	var b struct {
		From     int64  `json:"from"`
		Name     string `json:"name"`
		Username string `json:"username"`
		Text     string `json:"text"`
		Photo    bool   `json:"photo"`
		Caption  string `json:"caption"`
		// File sends a sample file: image, document, audio or archive.
		File      string   `json:"file"`
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
		Place     string   `json:"place"`
		Address   string   `json:"address"`
	}
	err := json.NewDecoder(r.Body).Decode(&b)
	place := b.Latitude != nil && b.Longitude != nil
	if err != nil || b.From <= 0 || (b.Text == "" && !b.Photo && b.File == "" && !place) {
		http.Error(w, `send {"from": 5550001, "name": "Beto", "text": "Hola"}, {"from": 5550001, "file": "image"} or `+
			`{"from": 5550001, "latitude": -34.6, "longitude": -58.38}`, http.StatusBadRequest)
		return
	}
	if b.Photo {
		b.File = samplefiles.Image
	}
	if b.Name == "" {
		b.Name = "Contacto " + strconv.FormatInt(b.From, 10)
	}
	extra := map[string]any{}
	if b.Caption != "" {
		extra["caption"] = b.Caption
	}
	if b.File != "" {
		sample, ok := samplefiles.For(b.File)
		if !ok {
			http.Error(w, `file is one of image, document, audio, archive`, http.StatusBadRequest)
			return
		}
		id := "fake-" + b.File + "-" + strconv.FormatInt(f.seq.Add(1), 10)
		f.tg.AddFile(telegramtest.File{ID: id, Body: sample.Body, MimeType: sample.MimeType})
		meta := map[string]any{"file_id": id, "file_unique_id": "u" + id, "file_size": len(sample.Body)}
		switch b.File {
		case samplefiles.Image:
			meta["width"], meta["height"] = 64, 64
			extra["photo"] = []map[string]any{meta}
		case samplefiles.Audio:
			meta["mime_type"], meta["duration"] = sample.MimeType, 1
			extra["voice"] = meta
		default:
			meta["mime_type"], meta["file_name"] = sample.MimeType, sample.Filename
			extra["document"] = meta
		}
	}
	if place {
		loc := map[string]any{"latitude": *b.Latitude, "longitude": *b.Longitude}
		extra["location"] = loc
		if b.Place != "" {
			extra["venue"] = map[string]any{"location": loc, "title": b.Place, "address": b.Address}
		}
	}
	first, last, _ := strings.Cut(b.Name, " ")
	update := f.tg.Message(telegramtest.From{ID: b.From, FirstName: first, LastName: last, Username: b.Username}, b.Text, extra)
	status, err := f.tg.Deliver(r.Context(), f.client, botID, update)
	if err != nil {
		http.Error(w, "omni has not registered a webhook yet: create the Telegram inbox first ("+err.Error()+")",
			http.StatusConflict)
		return
	}
	var sent struct {
		Message struct {
			MessageID int64 `json:"message_id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(update, &sent)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"omni_status": status, "message_id": sent.Message.MessageID})
}

// edit delivers an edited_message, as if the user changed one of their messages (spec 0055).
func (f *fake) edit(w http.ResponseWriter, r *http.Request) {
	var b struct {
		From      int64  `json:"from"`
		MessageID int64  `json:"message_id"`
		Text      string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.From <= 0 || b.MessageID <= 0 || b.Text == "" {
		http.Error(w, `send {"from": 5550001, "message_id": 3, "text": "Hola, perdón"} (message_id from /_fake/inbound)`,
			http.StatusBadRequest)
		return
	}
	now := time.Now()
	update := f.tg.EditedUpdate(telegramtest.From{ID: b.From, FirstName: "Contacto"}, b.MessageID, b.Text, now.Add(-time.Minute), now)
	status, err := f.tg.Deliver(r.Context(), f.client, botID, update)
	if err != nil {
		http.Error(w, "omni has not registered a webhook yet: create the Telegram inbox first ("+err.Error()+")",
			http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"omni_status": status})
}

// tap delivers a callback_query, as if the user tapped option n of a message with options
// omni sent (spec 0062).
func (f *fake) tap(w http.ResponseWriter, r *http.Request) {
	var b struct {
		From      int64 `json:"from"`
		MessageID int64 `json:"message_id"`
		Option    int   `json:"option"`
	}
	usage := `send {"from": 5550001, "message_id": 7, "option": 2} (message_id of a message with options in /_fake/sent)`
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.From <= 0 || b.MessageID <= 0 || b.Option < 1 {
		http.Error(w, usage, http.StatusBadRequest)
		return
	}
	var offered *telegramtest.Sent
	for _, s := range f.tg.Sent() {
		if s.MessageID == b.MessageID && len(s.Keyboard) >= b.Option {
			offered = &s
		}
	}
	if offered == nil {
		http.Error(w, usage, http.StatusBadRequest)
		return
	}
	update := f.tg.Tap(telegramtest.From{ID: b.From, FirstName: "Contacto"}, *offered, offered.Keyboard[b.Option-1].Data)
	status, err := f.tg.Deliver(r.Context(), f.client, botID, update)
	if err != nil {
		http.Error(w, "omni has not registered a webhook yet: create the Telegram inbox first ("+err.Error()+")",
			http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"omni_status": status})
}

// refuse makes editMessageText and deleteMessage fail ({"refuse": true}) or work again.
func (f *fake) refuse(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Refuse bool `json:"refuse"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		http.Error(w, `send {"refuse": true} or {"refuse": false}`, http.StatusBadRequest)
		return
	}
	f.tg.RefuseChanges(b.Refuse)
	w.WriteHeader(http.StatusNoContent)
}

// setToken revokes the bot token ({"ok": false}) or accepts it again ({"ok": true}).
func (f *fake) setToken(w http.ResponseWriter, r *http.Request) {
	var b struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		http.Error(w, `send {"ok": false} or {"ok": true}`, http.StatusBadRequest)
		return
	}
	f.tg.Revoke(f.token, !b.OK)
	w.WriteHeader(http.StatusNoContent)
}

// webhook changes what getWebhookInfo reports, to try the connection health (spec 0023):
// "moved" points the bot at another URL, "errors" reports failed deliveries a minute ago
// with updates waiting ({"errors": false} clears them). A move is undone by omni itself,
// when it registers its URL again (rotating the webhook token does).
func (f *fake) webhook(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Moved  *bool `json:"moved"`
		Errors *bool `json:"errors"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || (b.Moved == nil && b.Errors == nil) {
		http.Error(w, `send {"moved": true} or {"errors": true} (false to undo)`, http.StatusBadRequest)
		return
	}
	if b.Moved != nil && *b.Moved {
		f.tg.MoveWebhook(botID, "https://elsewhere.invalid/hook")
	}
	if b.Errors != nil {
		e := telegramtest.HookError{}
		if *b.Errors {
			e = telegramtest.HookError{LastErrorAt: time.Now().Add(-time.Minute), Pending: 12}
		}
		f.tg.SetHookError(botID, e)
	}
	w.WriteHeader(http.StatusNoContent)
}

// sent lists the messages omni sent through the bot.
func (f *fake) sent(w http.ResponseWriter, _ *http.Request) {
	type out struct {
		ChatID    int64  `json:"chat_id"`
		MessageID int64  `json:"message_id"`
		Text      string `json:"text"`
		// EditedTo is the newest text omni gave it (spec 0055); Deleted, whether omni took it back.
		EditedTo string `json:"edited_to,omitempty"`
		Deleted  bool   `json:"deleted,omitempty"`
	}
	edits := f.tg.Edits()
	list := []out{}
	for _, s := range f.tg.Sent() {
		o := out{ChatID: s.ChatID, MessageID: s.MessageID, Text: s.Text, Deleted: f.tg.Deleted(s.ChatID, s.MessageID)}
		for _, e := range edits {
			if e.ChatID == s.ChatID && e.MessageID == s.MessageID {
				o.EditedTo = e.Text
			}
		}
		list = append(list, o)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(list)
}
