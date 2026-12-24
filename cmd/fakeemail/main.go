// Command fakeemail serves a fake mail server for local trials (spec 0035 §11): IMAP and
// SMTP in memory, so the whole email flow can be tried without a real mailbox. Point omni
// at it with EMAIL_ALLOW_PRIVATE_NETWORK=true, create an email inbox with the values it
// prints (security "none"), then:
//
//	curl -X POST localhost:9096/_fake/inbound -d '{"from":"ana@cliente.test","name":"Ana","subject":"Pedido 42","text":"Hola"}'
//	curl -X POST localhost:9096/_fake/inbound -d '{"from":"ana@cliente.test","subject":"Con HTML","html":"<p>Hola <b>Ana</b></p><img src=\"https://example.com/p.png\">"}'
//	curl -X POST localhost:9096/_fake/inbound -d '{"from":"ana@cliente.test","subject":"Adjunto","text":"Va el PDF","file":"document"}'   # also image, audio, archive
//	curl -X POST localhost:9096/_fake/inbound -d '{"from":"ana@cliente.test","subject":"Fuera de la oficina","text":"Vuelvo el lunes","auto_reply":true}'
//	curl localhost:9096/_fake/sent
//	curl -X POST localhost:9096/_fake/password -d '{"password":"otra"}'   # the password changed: logins are refused
//	curl -X POST localhost:9096/_fake/smtp -d '{"fail":2}'                # the next 2 sends get a temporary error
//	curl -X POST localhost:9096/_fake/oauth -d '{"expires_in":60}'        # OAuth access tokens last 60 s
//	curl -X POST localhost:9096/_fake/oauth -d '{"revoke":true}'          # the owner removed omni: renewals fail
//
// It is also a fake Google and Microsoft (spec 0044) on the same port: point omni at it with
// EMAIL_OAUTH_DEV_URL=http://127.0.0.1:9096 and "Conectar con Google" signs the mailbox in
// with XOAUTH2.
//
// It listens on 127.0.0.1 only, and a production omni refuses private servers unless
// EMAIL_ALLOW_PRIVATE_NETWORK is set.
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
	"strings"
	"syscall"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/channels/email/emailtest"
	"github.com/Olmedo1996/omni/internal/modules/channels/email/oauth"
	"github.com/Olmedo1996/omni/internal/modules/channels/samplefiles"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9096", "address of the control API")
	imapAddr := flag.String("imap", "127.0.0.1:1143", "address of the IMAP server")
	smtpAddr := flag.String("smtp", "127.0.0.1:2525", "address of the SMTP server")
	user := flag.String("user", "soporte@empresa.test", "the mailbox address (also the user name)")
	pass := flag.String("password", "clave-dev", "the mailbox password")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	mail, err := emailtest.Start(*imapAddr, *smtpAddr, *user, *pass)
	if err != nil {
		log.Error("fakeemail could not start", "err", err)
		os.Exit(1)
	}
	defer mail.Close()
	f := &fake{mail: mail}

	o := emailtest.NewOAuth(mail, oauth.DevClientID, oauth.DevClientSecret)
	f.oauth = o
	mux := http.NewServeMux()
	mux.Handle("/oauth/", o.Handler())
	mux.HandleFunc("POST /_fake/oauth", f.oauthControl)
	mux.HandleFunc("POST /_fake/inbound", f.inbound)
	mux.HandleFunc("GET /_fake/sent", f.sent)
	mux.HandleFunc("POST /_fake/password", f.password)
	mux.HandleFunc("POST /_fake/smtp", f.smtp)

	imapHost, imapPort, _ := strings.Cut(mail.IMAPAddr, ":")
	smtpHost, smtpPort, _ := strings.Cut(mail.SMTPAddr, ":")
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf(`fake mail server, control API on http://%s
  EMAIL_ALLOW_PRIVATE_NETWORK=true
  Inbox fields: address=%s
    IMAP host=%s port=%s security=none user=%s password=%s
    SMTP host=%s port=%s security=none (same user and password)
  Or with Google / Microsoft (spec 0044): EMAIL_OAUTH_DEV_URL=http://%s
`, *addr, *user, imapHost, imapPort, *user, *pass, smtpHost, smtpPort, *addr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("fakeemail stopped", "err", err)
		os.Exit(1) //nolint:gocritic // the deferred Close does not matter on exit
	}
}

type fake struct {
	mail  *emailtest.Server
	oauth *emailtest.OAuth
}

// inbound puts a mail from a customer in INBOX; omni reads it at its next poll.
func (f *fake) inbound(w http.ResponseWriter, r *http.Request) {
	var b struct {
		From       string   `json:"from"`
		Name       string   `json:"name"`
		Subject    string   `json:"subject"`
		Text       string   `json:"text"`
		HTML       string   `json:"html"`
		Cc         []string `json:"cc"`
		MessageID  string   `json:"message_id"`
		InReplyTo  string   `json:"in_reply_to"`
		File       string   `json:"file"`
		AutoReply  bool     `json:"auto_reply"`
		References []string `json:"references"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.From == "" || (b.Text == "" && b.HTML == "" && b.File == "") {
		http.Error(w, `send {"from": "ana@cliente.test", "subject": "Hola", "text": "Hola"}`, http.StatusBadRequest)
		return
	}
	m := emailtest.Mail{From: b.From, FromName: b.Name, To: f.mail.Username, Cc: b.Cc, Subject: b.Subject, Text: b.Text,
		HTML: b.HTML, MessageID: b.MessageID, InReplyTo: b.InReplyTo, References: b.References}
	if b.AutoReply {
		m.Headers = map[string]string{"Auto-Submitted": "auto-replied"}
	}
	if b.File != "" {
		sample, ok := samplefiles.For(b.File)
		if !ok {
			http.Error(w, `file is one of image, document, audio, archive`, http.StatusBadRequest)
			return
		}
		m.Files = []emailtest.File{{Name: sample.Filename, Type: sample.MimeType, Body: sample.Body}}
	}
	uid, err := f.mail.Deliver(m.Raw())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"uid": uid})
}

// sent lists what omni sent by SMTP, the newest last.
func (f *fake) sent(w http.ResponseWriter, _ *http.Request) {
	type item struct {
		From string    `json:"from"`
		To   []string  `json:"to"`
		At   time.Time `json:"at"`
		Raw  string    `json:"raw"`
	}
	out := []item{}
	for _, s := range f.mail.Sent() {
		out = append(out, item{From: s.From, To: s.To, At: s.At, Raw: string(s.Raw)})
	}
	writeJSON(w, out)
}

func (f *fake) password(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.Password == "" {
		http.Error(w, `send {"password": "otra"}`, http.StatusBadRequest)
		return
	}
	f.mail.SetPassword(b.Password)
	w.WriteHeader(http.StatusNoContent)
}

func (f *fake) smtp(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Fail   int  `json:"fail"`
		Reject bool `json:"reject"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.Fail < 0 {
		http.Error(w, `send {"fail": 2} or {"reject": true}`, http.StatusBadRequest)
		return
	}
	f.mail.FailSends(b.Fail)
	f.mail.RejectSends(b.Reject)
	w.WriteHeader(http.StatusNoContent)
}

// oauthControl changes how long OAuth access tokens last, or revokes every grant.
func (f *fake) oauthControl(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ExpiresIn int  `json:"expires_in"`
		Revoke    bool `json:"revoke"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.ExpiresIn < 0 {
		http.Error(w, `send {"expires_in": 60} or {"revoke": true}`, http.StatusBadRequest)
		return
	}
	if b.ExpiresIn > 0 {
		f.oauth.SetExpiry(time.Duration(b.ExpiresIn) * time.Second)
	}
	if b.Revoke {
		f.oauth.Revoke()
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
