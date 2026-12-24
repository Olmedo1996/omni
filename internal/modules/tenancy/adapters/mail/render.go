// Package mail renders the invitation and health alert emails (es, en) and sends them
// with a mail.Sender.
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

// reasonTexts are the reasons of a health alert in words (spec 0023 §7). A code without a
// text is left out: the email never shows a raw code.
var reasonTexts = map[string]map[string]string{
	domain.LocaleES: { //nolint:gosec // texts of reason codes, no secret
		"credentials_invalid": "El proveedor rechazó las credenciales.",
		"webhook_moved":       "El webhook registrado en el proveedor ya no apunta a omni.",
		"phone_restricted":    "La cuenta está restringida o bloqueada en el proveedor.",
		"receipts_failing":    "Hay mensajes recibidos que no se pudieron procesar.",
		"token_expiring":      "El token de acceso vence en pocos días.",
		"delivery_errors":     "El proveedor tuvo errores al entregar eventos a omni.",
		"quality_low":         "El proveedor bajó la calidad de la cuenta.",
		"silent":              "No llegan mensajes desde hace más de lo configurado.",
		"receipts_backlog":    "Hay mensajes recibidos esperando ser procesados.",
		"check_failing":       "omni no pudo consultar al proveedor varias veces seguidas.",
	},
	domain.LocaleEN: { //nolint:gosec // texts of reason codes, no secret
		"credentials_invalid": "The provider rejected the credentials.",
		"webhook_moved":       "The webhook registered at the provider no longer points to omni.",
		"phone_restricted":    "The account is restricted or blocked at the provider.",
		"receipts_failing":    "Some received messages could not be processed.",
		"token_expiring":      "The access token expires in a few days.",
		"delivery_errors":     "The provider had errors delivering events to omni.",
		"quality_low":         "The provider lowered the quality of the account.",
		"silent":              "No messages have arrived for longer than configured.",
		"receipts_backlog":    "Some received messages are waiting to be processed.",
		"check_failing":       "omni could not reach the provider several times in a row.",
	},
}

type healthData struct {
	TenantName string
	InboxName  string
	Kind       string
	Reasons    []string
	Link       string
}

// RenderHealthAlert returns the health alert message in locale (es when unknown).
func RenderHealthAlert(locale string, e app.HealthAlertEmail) (mail.Message, error) {
	if locale != domain.LocaleEN {
		locale = domain.LocaleES
	}
	if e.Kind != app.HealthAlertProblem && e.Kind != app.HealthAlertRecovered && e.Kind != app.HealthAlertWebhookPaused {
		return mail.Message{}, fmt.Errorf("tenancy: unknown health alert %q", e.Kind)
	}
	d := healthData{TenantName: oneLine(e.TenantName), InboxName: oneLine(e.InboxName), Kind: e.Kind, Link: e.Link}
	for _, code := range e.Reasons {
		if t, ok := reasonTexts[locale][code]; ok {
			d.Reasons = append(d.Reasons, t)
		}
	}
	base := "health_alert." + locale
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
	return mail.Message{To: e.To, Subject: oneLine(subject.String()), Text: text.String(), HTML: html.String()}, nil
}

var _ app.HealthMailer = Mailer{}

// SendHealthAlert renders and sends the health alert email.
func (m Mailer) SendHealthAlert(ctx context.Context, locale string, e app.HealthAlertEmail) error {
	msg, err := RenderHealthAlert(locale, e)
	if err != nil {
		return err
	}
	return m.Sender.Send(ctx, msg)
}
