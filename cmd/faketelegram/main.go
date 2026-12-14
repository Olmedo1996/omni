// Command faketelegram serves a fake of the Telegram Bot API for local trials (spec 0021 §11),
// so the whole Telegram flow can be tried without a bot. Point omni at it with
// TELEGRAM_ENABLED=true and TELEGRAM_API_BASE_URL=http://127.0.0.1:9098, create a Telegram
// inbox with the token it prints (omni registers its webhook on its own), then:
//
//	curl -X POST localhost:9098/_fake/inbound -d '{"from":5550001,"name":"Beto","text":"Hola"}'
//	curl localhost:9098/_fake/sent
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
	"syscall"
	"time"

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
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.From <= 0 || (b.Text == "" && !b.Photo) {
		http.Error(w, `send {"from": 5550001, "name": "Beto", "text": "Hola"} or {"from": 5550001, "photo": true}`,
			http.StatusBadRequest)
		return
	}
	if b.Name == "" {
		b.Name = "Contacto " + strconv.FormatInt(b.From, 10)
	}
	var extra map[string]any
	if b.Photo {
		extra = map[string]any{"photo": []map[string]any{
			{"file_id": "fake-photo-small", "file_unique_id": "fake-photo-s", "width": 90, "height": 90},
			{"file_id": "fake-photo", "file_unique_id": "fake-photo-l", "width": 800, "height": 800},
		}}
	}
	first, last, _ := strings.Cut(b.Name, " ")
	update := f.tg.Message(telegramtest.From{ID: b.From, FirstName: first, LastName: last, Username: b.Username}, b.Text, extra)
	status, err := f.tg.Deliver(r.Context(), f.client, botID, update)
	if err != nil {
		http.Error(w, "omni has not registered a webhook yet: create the Telegram inbox first ("+err.Error()+")",
			http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"omni_status": status})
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
	}
	list := []out{}
	for _, s := range f.tg.Sent() {
		list = append(list, out{ChatID: s.ChatID, MessageID: s.MessageID, Text: s.Text})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(list)
}
