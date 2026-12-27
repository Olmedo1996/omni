package email_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/email"
	"github.com/Olmedo1996/omni/internal/modules/channels/email/emailtest"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

func TestParse_TextHTMLAndThreadHeaders(t *testing.T) {
	raw := emailtest.Mail{
		From: "Beto@Cliente.test", FromName: "Beto Pérez", To: "soporte@empresa.test", Cc: []string{"Jefa@Cliente.test"},
		Subject: "Mi pedido ñandú", Text: "Hola, ¿dónde está mi pedido?\n\nEl lun, 1 dic 2026, Soporte <soporte@empresa.test> escribió:\n> Gracias por escribir",
		HTML:      `<p>Hola</p><script>alert(1)</script><img src="https://tracker.test/p.gif"><a href="javascript:alert(1)">x</a>`,
		MessageID: "abc@cliente.test", InReplyTo: "omni.1@empresa.test", References: []string{"r1@x", "omni.1@empresa.test"},
	}.Raw()
	p, err := email.Parse(raw)
	require.NoError(t, err)
	assert.Equal(t, "abc@cliente.test", p.MessageID)
	assert.Equal(t, "omni.1@empresa.test", p.InReplyTo)
	assert.Equal(t, []string{"r1@x", "omni.1@empresa.test"}, p.References)
	assert.Equal(t, "Mi pedido ñandú", p.Subject)
	assert.Equal(t, email.Address{Name: "Beto Pérez", Address: "beto@cliente.test"}, p.From)
	assert.Equal(t, []string{"jefa@cliente.test"}, p.Cc)
	assert.Equal(t, "Hola, ¿dónde está mi pedido?", p.Reply)
	assert.NotContains(t, p.HTML, "script")
	assert.NotContains(t, p.HTML, "javascript:")
	assert.True(t, p.HasRemoteImages)
	assert.False(t, p.AutoReply)
	assert.False(t, p.Own)
}

func TestParse_AutoReplyBounceOwnAndAttachments(t *testing.T) {
	auto, err := email.Parse(emailtest.Mail{From: "a@b.test", To: "s@e.test", Subject: "Fuera de la oficina", Text: "Vuelvo el lunes",
		Headers: map[string]string{"Auto-Submitted": "auto-replied"}}.Raw())
	require.NoError(t, err)
	assert.True(t, auto.AutoReply)

	bounce, err := email.Parse(emailtest.Mail{From: "MAILER-DAEMON@mx.test", To: "s@e.test", Subject: "Undelivered", Text: "x"}.Raw())
	require.NoError(t, err)
	assert.True(t, bounce.Bounce)

	own, err := email.Parse(emailtest.Mail{From: "s@e.test", To: "c@x.test", Subject: "Re", Text: "x", MessageID: email.MessageIDFor("m1", "s@e.test")}.Raw())
	require.NoError(t, err)
	assert.True(t, own.Own)

	files, err := email.Parse(emailtest.Mail{From: "c@x.test", To: "s@e.test", Subject: "Factura", Text: "Adjunto",
		Files: []emailtest.File{{Name: "factura.pdf", Type: "application/pdf", Body: []byte("%PDF-1.4 hola")},
			{Name: "logo.png", Type: "image/png", Body: []byte{0x89, 'P', 'N', 'G'}, Inline: true, ContentID: "logo1"}}}.Raw())
	require.NoError(t, err)
	require.Len(t, files.Parts, 2)
	assert.Equal(t, "factura.pdf", files.Parts[0].Filename)
	assert.Equal(t, "application/pdf", files.Parts[0].MimeType)
	assert.EqualValues(t, len("%PDF-1.4 hola"), files.Parts[0].Size)
	assert.True(t, files.Parts[1].Inline)
	assert.Equal(t, "logo1", files.Parts[1].ContentID)

	body, ct, err := email.ExtractPart(emailtest.Mail{From: "c@x.test", To: "s@e.test", Subject: "Factura", Text: "Adjunto",
		Files: []emailtest.File{{Name: "factura.pdf", Type: "application/pdf", Body: []byte("%PDF-1.4 hola")}}}.Raw(), files.Parts[0].Index)
	require.NoError(t, err)
	assert.Equal(t, "%PDF-1.4 hola", string(body))
	assert.Equal(t, "application/pdf", ct)

	_, err = email.Parse([]byte("Subject: sin remitente\r\n\r\nhola"))
	assert.ErrorIs(t, err, email.ErrNoSender)
}

func TestTrimReply(t *testing.T) {
	cases := map[string]string{
		"Gracias!\n\nOn Mon, Dec 1, 2026 at 10:00 AM Soporte <s@e.test> wrote:\n> hola":     "Gracias!",
		"Listo\n\n-----Original Message-----\nFrom: x":                                      "Listo",
		"Ok\n\nDe: Soporte <s@e.test>\nEnviado: lunes\nPara: yo":                            "Ok",
		"Arriba\n\n> citado\n> más":                                                         "Arriba",
		"> solo cita":                                                                       "> solo cita",
		"Sí\n\nEl lun., 1 dic. 2026 10:00, Soporte <\ns@e.test> escribió:\n> x":             "Sí",
		"Primera línea\nSegunda línea":                                                      "Primera línea\nSegunda línea",
		"Respuesta\n\nOn Mon, Dec 1, 2026 at 10:00 AM Soporte\n<s@e.test> wrote:\n\n> hola": "Respuesta",
	}
	for in, want := range cases {
		assert.Equal(t, want, email.TrimReply(in), in)
	}
}

func TestSanitize_KnownAttacks(t *testing.T) {
	attacks := []string{
		`<script>alert(1)</script>`, `<img src=x onerror=alert(1)>`, `<a href="javascript:alert(1)">x</a>`,
		`<iframe src="https://evil.test"></iframe>`, `<object data="x"></object>`, `<form action="https://evil.test"><input></form>`,
		`<div style="background:url(https://evil.test/x)">x</div>`, `<svg onload=alert(1)>`, `<style>body{background:url(x)}</style>`,
		`<meta http-equiv="refresh" content="0;url=https://evil.test">`, `<a href="data:text/html,<script>alert(1)</script>">x</a>`,
		`<base href="https://evil.test/">`, `<link rel=stylesheet href="https://evil.test/x.css">`,
	}
	for _, a := range attacks {
		out := strings.ToLower(email.Sanitize(a))
		for _, bad := range []string{"<script", "onerror", "javascript:", "<iframe", "<object", "<form", "url(", "onload", "<style", "<meta", "data:text", "<base", "<link"} {
			assert.NotContains(t, out, bad, a)
		}
	}
	kept := email.Sanitize(`<table><tr><td style="color: red; padding: 4px">Hola</td></tr></table><a href="https://ok.test">ok</a>`)
	assert.Contains(t, kept, "<td")
	assert.Contains(t, kept, "color: red")
	assert.Contains(t, kept, `target="_blank"`)
}

func TestOutgoing_HeadersQuoteAndSender(t *testing.T) {
	assert.Equal(t, "Re: Pedido", email.ReplySubject("Pedido"))
	assert.Equal(t, "RE: Pedido", email.ReplySubject("RE: Pedido"))
	assert.Equal(t, "Ana de Empresa", email.SenderName(true, "Ana", "Empresa", "es"))
	assert.Equal(t, "Ana from Empresa", email.SenderName(true, "Ana", "Empresa", "en"))
	assert.Equal(t, "Empresa", email.SenderName(false, "Ana", "Empresa", "es"))
	refs := email.ThreadReferences([]string{"a@x"}, "b@x")
	assert.Equal(t, []string{"a@x", "b@x"}, refs)
	assert.Equal(t, "omni.m1@empresa.test", email.MessageIDFor("m1", "soporte@empresa.test"))
}

func TestNormalize(t *testing.T) {
	p := email.Provider{}
	a, err := p.Normalize(map[string]string{
		"address": "Soporte@Empresa.test", "imap_host": "imap.empresa.test", "imap_port": "993", "imap_security": "tls",
		"smtp_host": "smtp.empresa.test", "smtp_port": "587", "smtp_security": "starttls", "import_days": "7",
	}, map[string]string{"imap_password": "secreto"})
	require.NoError(t, err)
	assert.Equal(t, "soporte@empresa.test", a.ExternalID)
	m := email.FromAccount(a.Config, a.Credentials)
	assert.Equal(t, "soporte@empresa.test", m.IMAP.Username)
	assert.Equal(t, "soporte@empresa.test", m.SMTP.Username)
	assert.Equal(t, "secreto", m.SMTP.Password)
	assert.Equal(t, 7, m.ImportDays)

	_, err = p.Normalize(map[string]string{"address": "no", "imap_host": "x y", "imap_port": "0", "imap_security": "ssl",
		"smtp_host": "s", "smtp_port": "25", "smtp_security": "tls", "import_days": "30"}, map[string]string{"imap_password": "p"})
	var ve *integrations.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Len(t, ve.Fields, 5)
}

// fakeAccount returns the account of a mailbox on the fake servers.
func fakeAccount(t *testing.T, s *emailtest.Server, extra map[string]string) integrations.Account {
	t.Helper()
	ih, ip, _ := strings.Cut(s.IMAPAddr, ":")
	sh, sp, _ := strings.Cut(s.SMTPAddr, ":")
	cfg := map[string]string{"address": s.Username, "imap_host": ih, "imap_port": ip, "imap_security": "none",
		"smtp_host": sh, "smtp_port": sp, "smtp_security": "none"}
	for k, v := range extra {
		cfg[k] = v
	}
	a, err := email.Provider{}.Normalize(cfg, map[string]string{"imap_password": "clave"})
	require.NoError(t, err)
	return a
}

func startFake(t *testing.T) *emailtest.Server {
	t.Helper()
	s, err := emailtest.Start("127.0.0.1:0", "127.0.0.1:0", "soporte@empresa.test", "clave")
	require.NoError(t, err)
	t.Cleanup(s.Close)
	return s
}

func TestVerify_AgainstFakeServers(t *testing.T) {
	s := startFake(t)
	ctx := context.Background()
	lan := email.Network{AllowPrivate: true, Timeout: 5 * time.Second}
	a := fakeAccount(t, s, nil)
	require.NoError(t, email.Provider{Net: lan}.Verify(ctx, a))

	// Private network refused by default (and no TLS refused too).
	var rej *integrations.RejectedError
	require.ErrorAs(t, email.Provider{}.Verify(ctx, a), &rej)
	assert.Equal(t, email.RejectInsecure, rej.Code)

	s.SetPassword("otra")
	require.ErrorAs(t, email.Provider{Net: lan}.Verify(ctx, a), &rej)
	assert.Equal(t, email.RejectIMAPLogin, rej.Code)
}

func TestPull_OnlyNewMailOnceAndInOrder(t *testing.T) {
	s := startFake(t)
	ctx := context.Background()
	lan := email.Network{AllowPrivate: true, Timeout: 5 * time.Second}
	a := fakeAccount(t, s, nil)
	pl := email.Puller{Net: lan}
	now := time.Now()
	_, err := s.Deliver(emailtest.Mail{From: "viejo@x.test", To: s.Username, Subject: "Antes de conectar", Text: "viejo"}.Raw())
	require.NoError(t, err)

	// First reading: only sets the cursor after what is already there.
	res, err := pl.Pull(ctx, channels.PullInput{Config: a.Config, Credentials: a.Credentials, Now: now, Limit: 10})
	require.NoError(t, err)
	assert.Empty(t, res.Events)
	assert.EqualValues(t, 2, res.State.NextUID)

	_, err = s.Deliver(emailtest.Mail{From: "beto@x.test", FromName: "Beto", To: s.Username, Subject: "Hola", Text: "Primero",
		Files: []emailtest.File{{Name: "a.pdf", Type: "application/pdf", Body: []byte("pdf")}}}.Raw())
	require.NoError(t, err)
	_, err = s.Deliver(emailtest.Mail{From: s.Username, To: "beto@x.test", Subject: "propio", Text: "x", MessageID: email.MessageIDFor("m9", s.Username)}.Raw())
	require.NoError(t, err)
	_, err = s.Deliver(emailtest.Mail{From: "ana@x.test", To: s.Username, Subject: "Otra", Text: "Segundo"}.Raw())
	require.NoError(t, err)

	res, err = pl.Pull(ctx, channels.PullInput{Config: a.Config, Credentials: a.Credentials, State: res.State, Now: now, Limit: 10})
	require.NoError(t, err)
	require.Len(t, res.Events, 2) // our own copy is skipped
	assert.Equal(t, "beto@x.test", res.Events[0].ContactRef)
	assert.Equal(t, "Primero", res.Events[0].Text)
	assert.Equal(t, "Hola", res.Events[0].Email.Subject)
	require.Len(t, res.Events[0].Media, 1)
	assert.Equal(t, "a.pdf", res.Events[0].Media[0].Filename)
	assert.Equal(t, "ana@x.test", res.Events[1].ContactRef)
	assert.EqualValues(t, 5, res.State.NextUID)
	require.NoError(t, res.Events[0].Validate())

	again, err := pl.Pull(ctx, channels.PullInput{Config: a.Config, Credentials: a.Credentials, State: res.State, Now: now, Limit: 10})
	require.NoError(t, err)
	assert.Empty(t, again.Events)

	s.SetPassword("cambiada")
	_, err = pl.Pull(ctx, channels.PullInput{Config: a.Config, Credentials: a.Credentials, State: res.State, Now: now, Limit: 10})
	assert.True(t, errors.Is(err, channels.ErrPullLogin))
}

// Mail that arrives between connecting and the first reading is not lost: Describe keeps
// where INBOX stood when the mailbox was connected.
func TestPull_FirstReadingStartsWhereConnectingLeftIt(t *testing.T) {
	s := startFake(t)
	ctx := context.Background()
	lan := email.Network{AllowPrivate: true, Timeout: 5 * time.Second}
	a := fakeAccount(t, s, nil)
	_, err := s.Deliver(emailtest.Mail{From: "viejo@x.test", To: s.Username, Subject: "Antes", Text: "viejo"}.Raw())
	require.NoError(t, err)
	described, err := email.Provider{Net: lan}.Describe(ctx, a)
	require.NoError(t, err)
	assert.Equal(t, "2", described[email.ConfigStartUID])
	_, err = s.Deliver(emailtest.Mail{From: "nuevo@x.test", To: s.Username, Subject: "Después", Text: "nuevo"}.Raw())
	require.NoError(t, err)

	cfg := map[string]string{}
	for k, v := range a.Config {
		cfg[k] = v
	}
	for k, v := range described {
		cfg[k] = v
	}
	res, err := email.Puller{Net: lan}.Pull(ctx, channels.PullInput{Config: cfg, Credentials: a.Credentials, Now: time.Now(), Limit: 10})
	require.NoError(t, err)
	require.Len(t, res.Events, 1)
	assert.Equal(t, "nuevo@x.test", res.Events[0].ContactRef)
}

func TestSend_ReplyWithThreadHeadersAndCc(t *testing.T) {
	s := startFake(t)
	ctx := context.Background()
	lan := email.Network{AllowPrivate: true, Timeout: 5 * time.Second}
	m := email.FromAccount(fakeAccount(t, s, nil).Config, map[string]string{"imap_password": "clave"})
	o := email.Outgoing{
		MessageID: email.MessageIDFor("msg1", m.Address), FromName: "Ana de Empresa", FromAddress: m.Address,
		To: "beto@x.test", Cc: []string{"jefa@x.test"}, Bcc: []string{"archivo@empresa.test"},
		Subject: email.ReplySubject("Mi pedido"), InReplyTo: "abc@x.test", References: email.ThreadReferences([]string{"r0@x.test"}, "abc@x.test"),
		Text: "Ya sale hoy.", Quote: &email.Quote{Date: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), FromName: "Beto", FromAddress: "beto@x.test", Text: "¿Dónde está?"},
		Files: []email.File{{Filename: "guia.txt", MimeType: "text/plain", Body: strings.NewReader("seguimiento 123")}},
	}
	require.NoError(t, lan.Send(ctx, m.SMTP, o))
	sent := s.Sent()
	require.Len(t, sent, 1)
	assert.ElementsMatch(t, []string{"beto@x.test", "jefa@x.test", "archivo@empresa.test"}, sent[0].To)
	p, err := email.Parse(sent[0].Raw)
	require.NoError(t, err)
	assert.Equal(t, "omni.msg1@empresa.test", p.MessageID)
	assert.Equal(t, "abc@x.test", p.InReplyTo)
	assert.Equal(t, []string{"r0@x.test", "abc@x.test"}, p.References)
	assert.Equal(t, "Re: Mi pedido", p.Subject)
	assert.Equal(t, "Ana de Empresa", p.From.Name)
	assert.Equal(t, []string{"jefa@x.test"}, p.Cc)
	assert.NotContains(t, string(sent[0].Raw), "archivo@empresa.test") // Bcc is not in the headers
	assert.Contains(t, p.Text, "> ¿Dónde está?")
	assert.Equal(t, "Ya sale hoy.", p.Reply)
	require.Len(t, p.Parts, 1)
	assert.Equal(t, "guia.txt", p.Parts[0].Filename)

	s.RejectSends(true)
	err = lan.Send(ctx, m.SMTP, o)
	var se *email.SendError
	require.ErrorAs(t, err, &se)
	assert.True(t, se.Permanent)
	s.RejectSends(false)
	s.FailSends(1)
	err = lan.Send(ctx, m.SMTP, o)
	require.ErrorAs(t, err, &se)
	assert.False(t, se.Permanent)
}

func TestSend_CampaignUnsubscribe(t *testing.T) {
	s := startFake(t)
	ctx := context.Background()
	lan := email.Network{AllowPrivate: true, Timeout: 5 * time.Second}
	m := email.FromAccount(fakeAccount(t, s, nil).Config, map[string]string{"imap_password": "clave"})
	o := email.Outgoing{
		MessageID: email.MessageIDFor("msg2", m.Address), FromName: "Empresa", FromAddress: m.Address,
		To: "beto@x.test", Subject: "Novedades", Text: "Hola Beto.",
		ListUnsubscribe: "https://omni.test/api/public/v1/unsubscribe/tok", UnsubscribePage: "https://omni.test/unsubscribe/tok",
	}
	require.NoError(t, lan.Send(ctx, m.SMTP, o))
	sent := s.Sent()
	require.Len(t, sent, 1)
	raw := string(sent[0].Raw)
	assert.Contains(t, raw, "List-Unsubscribe: <https://omni.test/api/public/v1/unsubscribe/tok>")
	assert.Contains(t, raw, "List-Unsubscribe-Post: List-Unsubscribe=One-Click")
	p, err := email.Parse(sent[0].Raw)
	require.NoError(t, err)
	assert.Contains(t, p.Text, "Date de baja: https://omni.test/unsubscribe/tok")
	assert.Contains(t, p.HTML, `href="https://omni.test/unsubscribe/tok"`)

	o.MessageID, o.ListUnsubscribe, o.UnsubscribePage = email.MessageIDFor("msg3", m.Address), "", ""
	require.NoError(t, lan.Send(ctx, m.SMTP, o))
	assert.NotContains(t, string(s.Sent()[1].Raw), "List-Unsubscribe")
}
