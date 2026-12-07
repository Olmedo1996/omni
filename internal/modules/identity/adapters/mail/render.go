// Package mail renders the identity emails (es, en) and sends them with a mail.Sender.
package mail

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/mail"
)

//go:embed templates/*.tmpl
var files embed.FS

var (
	texts = texttemplate.Must(texttemplate.New("").ParseFS(files, "templates/*.subject.tmpl", "templates/*.txt.tmpl"))
	htmls = htmltemplate.Must(htmltemplate.New("").ParseFS(files, "templates/*.html.tmpl"))
)

// data has no display name on purpose: anyone can sign up with someone else's email and
// a name of their choosing, and our emails must not carry text an attacker wrote.
type data struct {
	Link string
}

// Render returns the message of kind in locale (es when unknown) for to with link.
func Render(kind app.EmailKind, locale string, to domain.User, link string) (mail.Message, error) {
	if locale != domain.LocaleEN {
		locale = domain.LocaleES
	}
	base := string(kind) + "." + locale
	d := data{Link: link}
	var subject, text, html bytes.Buffer
	if err := texts.ExecuteTemplate(&subject, base+".subject.tmpl", d); err != nil {
		return mail.Message{}, fmt.Errorf("identity: render %s: %w", base, err)
	}
	if err := texts.ExecuteTemplate(&text, base+".txt.tmpl", d); err != nil {
		return mail.Message{}, fmt.Errorf("identity: render %s: %w", base, err)
	}
	if err := htmls.ExecuteTemplate(&html, base+".html.tmpl", d); err != nil {
		return mail.Message{}, fmt.Errorf("identity: render %s: %w", base, err)
	}
	return mail.Message{To: to.Email, Subject: strings.TrimSpace(subject.String()), Text: text.String(), HTML: html.String()}, nil
}

// Mailer implements app.Mailer.
type Mailer struct {
	Sender mail.Sender
}

var _ app.Mailer = Mailer{}

// Send renders and sends one email.
func (m Mailer) Send(ctx context.Context, kind app.EmailKind, locale string, to domain.User, link string) error {
	msg, err := Render(kind, locale, to, link)
	if err != nil {
		return err
	}
	return m.Sender.Send(ctx, msg)
}
