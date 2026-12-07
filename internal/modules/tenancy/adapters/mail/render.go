// Package mail renders the invitation email (es, en) and sends it with a mail.Sender.
package mail

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	"github.com/Olmedo1996/omni/internal/platform/mail"
)

//go:embed templates/*.tmpl
var files embed.FS

var (
	texts = texttemplate.Must(texttemplate.New("").ParseFS(files, "templates/*.subject.tmpl", "templates/*.txt.tmpl"))
	htmls = htmltemplate.Must(htmltemplate.New("").ParseFS(files, "templates/*.html.tmpl"))
)

var roleNames = map[string]map[domain.Role]string{
	domain.LocaleES: {domain.RoleAdmin: "administrador/a", domain.RoleSupervisor: "supervisor/a", domain.RoleAgent: "agente"},
	domain.LocaleEN: {domain.RoleAdmin: "admin", domain.RoleSupervisor: "supervisor", domain.RoleAgent: "agent"},
}

// data: the company and inviter names are written by an admin of the company; html/
// template escapes them, and the subject drops line breaks.
type data struct {
	InviterName string
	TenantName  string
	Role        string
	Link        string
	Expires     string
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Render returns the invitation message in locale (es when unknown).
func Render(locale string, e app.InvitationEmail) (mail.Message, error) {
	if locale != domain.LocaleEN {
		locale = domain.LocaleES
	}
	inviter := oneLine(e.InviterName)
	if inviter == "" {
		inviter = map[string]string{domain.LocaleES: "Alguien", domain.LocaleEN: "Someone"}[locale]
	}
	d := data{
		InviterName: inviter, TenantName: oneLine(e.TenantName), Role: roleNames[locale][e.Role], Link: e.Link,
		Expires: e.ExpiresAt.UTC().Format("2006-01-02 15:04 UTC"),
	}
	base := "invitation." + locale
	var subject, text, html bytes.Buffer
	if err := texts.ExecuteTemplate(&subject, base+".subject.tmpl", d); err != nil {
		return mail.Message{}, fmt.Errorf("tenancy: render %s: %w", base, err)
	}
	if err := texts.ExecuteTemplate(&text, base+".txt.tmpl", d); err != nil {
		return mail.Message{}, fmt.Errorf("tenancy: render %s: %w", base, err)
	}
	if err := htmls.ExecuteTemplate(&html, base+".html.tmpl", d); err != nil {
		return mail.Message{}, fmt.Errorf("tenancy: render %s: %w", base, err)
	}
	return mail.Message{To: e.To, Subject: strings.TrimSpace(subject.String()), Text: text.String(), HTML: html.String()}, nil
}

// Mailer implements app.Mailer.
type Mailer struct {
	Sender mail.Sender
}

var _ app.Mailer = Mailer{}

// SendInvitation renders and sends the invitation email.
func (m Mailer) SendInvitation(ctx context.Context, locale string, e app.InvitationEmail) error {
	msg, err := Render(locale, e)
	if err != nil {
		return err
	}
	return m.Sender.Send(ctx, msg)
}
