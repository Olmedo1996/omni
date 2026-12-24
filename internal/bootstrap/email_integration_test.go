//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/email/emailtest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type emailMsg struct {
	ID       string `json:"id"`
	Dir      string `json:"direction"`
	Body     string `json:"body"`
	Delivery string `json:"delivery_status"`
	Email    *struct {
		Subject   string   `json:"subject"`
		From      string   `json:"from"`
		Cc        []string `json:"cc"`
		AutoReply bool     `json:"auto_reply"`
		HasHTML   bool     `json:"has_html"`
		Remote    bool     `json:"has_remote_images"`
		Quote     bool     `json:"quote_previous"`
	} `json:"email"`
}

type emailEnv struct {
	t      *testing.T
	e      *testkit.Env
	srv    *emailtest.Server
	admin  *testkit.Client
	tenant string
	inbox  string
}

const mailbox = "soporte@empresa.test"

// newEmail connects a mailbox of the fake server (IMAP and SMTP on 127.0.0.1, so private
// networks are allowed) and reads it every second.
func newEmail(t *testing.T, before ...emailtest.Mail) *emailEnv {
	t.Helper()
	srv, err := emailtest.Start("127.0.0.1:0", "127.0.0.1:0", mailbox, "clave")
	require.NoError(t, err)
	t.Cleanup(srv.Close)
	for _, m := range before {
		_, err := srv.Deliver(m.Raw())
		require.NoError(t, err)
	}
	e := testkit.New(t, func(c *config.Config) {
		c.Email = config.Email{Enabled: true, PollInterval: time.Second, AllowPrivateNetwork: true}
	})
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	admin.Activate(tenant)
	ih, ip, _ := strings.Cut(srv.IMAPAddr, ":")
	sh, sp, _ := strings.Cut(srv.SMTPAddr, ":")
	body, err := json.Marshal(map[string]any{"provider": "email", "name": "Soporte", "config": map[string]string{
		"address": mailbox, "imap_host": ih, "imap_port": ip, "imap_security": "none",
		"smtp_host": sh, "smtp_port": sp, "smtp_security": "none",
	}, "credentials": map[string]string{"imap_password": "clave"}})
	require.NoError(t, err)
	in := testkit.Decode[struct {
		ID         string `json:"id"`
		Connection struct {
			ExternalID string `json:"external_id"`
		} `json:"connection"`
	}](t, admin.Do(http.MethodPost, "/api/v1/inboxes", string(body)), http.StatusCreated)
	require.Equal(t, mailbox, in.Connection.ExternalID)
	e.WithWorker()
	return &emailEnv{t: t, e: e, srv: srv, admin: admin, tenant: tenant.String(), inbox: in.ID}
}

func (w *emailEnv) deliver(m emailtest.Mail) {
	w.t.Helper()
	_, err := w.srv.Deliver(m.Raw())
	require.NoError(w.t, err)
}

// conversation waits for the conversation of the contact with that address.
func (w *emailEnv) conversation(addr string) string {
	w.t.Helper()
	q := `SELECT count(*) FROM conversations c JOIN contact_identities i ON i.tenant_id = c.tenant_id AND i.contact_id = c.contact_id
		WHERE c.tenant_id = $1 AND i.external_id = $2`
	waitFor(w.t, "conversation of "+addr, func() bool { return w.e.Count(q, w.tenant, addr) > 0 })
	var id string
	require.NoError(w.t, w.e.DB.Pool.QueryRow(context.Background(), strings.Replace(q, "count(*)", "c.id::text", 1)+` LIMIT 1`,
		w.tenant, addr).Scan(&id))
	return id
}

func (w *emailEnv) messages(conv string) []emailMsg {
	w.t.Helper()
	return testkit.Decode[struct {
		Items []emailMsg `json:"items"`
	}](w.t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/messages", ""), http.StatusOK).Items
}

func (w *emailEnv) incoming(conv string, n int) []emailMsg {
	w.t.Helper()
	waitFor(w.t, "incoming mails", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND direction = 'incoming'`, conv) >= n
	})
	var out []emailMsg
	for _, m := range w.messages(conv) {
		if m.Dir == "incoming" {
			out = append(out, m)
		}
	}
	return out
}

// Spec 0035 §11 through the whole stack with a fake mail server: only mail after
// connecting, the contact created by hand found by its address, the HTML kept apart, a
// reply with CC in the same thread, our own copy skipped, an answer in the same
// conversation and an out-of-office stored without running rules.
func TestEmail_EndToEnd(t *testing.T) {
	w := newEmail(t, emailtest.Mail{From: "viejo@cliente.test", To: mailbox, Subject: "Antes", Text: "viejo"})
	contact := testkit.Decode[struct {
		ID string `json:"id"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/contacts", `{"name":"Ana Paz","email":"ana@cliente.test"}`), http.StatusCreated)

	w.deliver(emailtest.Mail{From: "Ana <ana@cliente.test>", To: mailbox, Cc: []string{"jefe@cliente.test"},
		Subject: "Pedido 42", MessageID: "m1@cliente.test", Text: "Hola, ¿dónde está mi pedido?",
		HTML: `<p>Hola, <b>¿dónde está mi pedido?</b></p><img src="https://tracker.test/p.gif"><script>alert(1)</script>`})
	conv := w.conversation("ana@cliente.test")
	got := w.incoming(conv, 1)
	require.Len(t, got, 1)
	require.Equal(t, "Hola, ¿dónde está mi pedido?", got[0].Body)
	require.NotNil(t, got[0].Email)
	require.Equal(t, "Pedido 42", got[0].Email.Subject)
	require.Equal(t, "ana@cliente.test", got[0].Email.From)
	require.True(t, got[0].Email.HasHTML)
	require.True(t, got[0].Email.Remote)
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM messages WHERE body = 'viejo'`), "mail before connecting is not imported")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contacts WHERE tenant_id = $1 AND email = 'ana@cliente.test'`, w.tenant))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND contact_id = $2`, conv, contact.ID),
		"the contact created by hand gets the mail")

	html := testkit.Decode[struct {
		HTML   string `json:"html"`
		Remote bool   `json:"has_remote_images"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/messages/"+got[0].ID+"/email", ""), http.StatusOK)
	require.Contains(t, html.HTML, "<b>")
	require.NotContains(t, html.HTML, "<script")
	require.True(t, html.Remote)

	// The reply: CC kept from the mail plus one more, "Re:" subject, thread headers.
	reply := testkit.Decode[emailMsg](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"message","body":"Sale mañana.","client_message_id":"r-1","email":{"cc":["jefe@cliente.test","Ventas@Empresa.test"]}}`),
		http.StatusCreated)
	require.NotNil(t, reply.Email)
	require.Equal(t, "Re: Pedido 42", reply.Email.Subject)
	require.True(t, reply.Email.Quote)
	waitFor(t, "reply sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'sent'`, reply.ID) == 1
	})
	sent := w.srv.Sent()
	require.Len(t, sent, 1)
	require.ElementsMatch(t, []string{"ana@cliente.test", "jefe@cliente.test", "ventas@empresa.test"}, sent[0].To)
	raw := string(sent[0].Raw)
	require.Contains(t, raw, "In-Reply-To: <m1@cliente.test>")
	require.Contains(t, raw, "Subject: Re: Pedido 42")
	require.Contains(t, raw, "Message-ID: <omni."+reply.ID+"@empresa.test>")
	require.Contains(t, raw, "Soporte") // the inbox name in the From

	// The list shows the subject of the newest mail as the row's second line (spec 0039).
	list := testkit.Decode[struct {
		Items []struct {
			ID      string `json:"id"`
			Subject string `json:"subject"`
		} `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK)
	require.Len(t, list.Items, 1)
	require.Equal(t, "Re: Pedido 42", list.Items[0].Subject)

	// Some servers keep a copy of what was sent in INBOX: omni skips its own mail.
	_, err := w.srv.Deliver(sent[0].Raw)
	require.NoError(t, err)

	// Ana answers the reply, and an out-of-office arrives: both in the same conversation.
	w.deliver(emailtest.Mail{From: "ana@cliente.test", To: mailbox, Subject: "Re: Pedido 42", MessageID: "m2@cliente.test",
		InReplyTo: "omni." + reply.ID + "@empresa.test", Text: "¡Gracias!\n\nEl lun, Soporte escribió:\n> Sale mañana."})
	w.deliver(emailtest.Mail{From: "ana@cliente.test", To: mailbox, Subject: "Fuera de la oficina", MessageID: "m3@cliente.test",
		Headers: map[string]string{"Auto-Submitted": "auto-replied"}, Text: "Vuelvo el lunes."})
	got = w.incoming(conv, 3)
	require.Len(t, got, 3)
	bodies := map[string]emailMsg{}
	for _, m := range got {
		bodies[m.Body] = m
	}
	require.Contains(t, bodies, "¡Gracias!", "the quoted text is cut from the body")
	require.False(t, bodies["¡Gracias!"].Email.AutoReply)
	require.True(t, bodies["Vuelvo el lunes."].Email.AutoReply)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, w.tenant), "one conversation")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE direction = 'outgoing'`), "our own copy is not a message")
}

// Reading the same mail again (a crash after reading, or two pulls) stores nothing twice:
// the receipt key is the mailbox's UIDVALIDITY and the UID.
func TestEmail_ReadingAgainIsIdempotent(t *testing.T) {
	w := newEmail(t)
	w.deliver(emailtest.Mail{From: "luis@cliente.test", To: mailbox, Subject: "Hola", Text: "uno"})
	conv := w.conversation("luis@cliente.test")
	w.incoming(conv, 1)
	// Move the cursor back as if the pull had never saved it.
	w.e.Exec(`UPDATE email_mailboxes SET next_uid = 1, next_poll_at = now() WHERE tenant_id = $1`, w.tenant)
	w.deliver(emailtest.Mail{From: "luis@cliente.test", To: mailbox, Subject: "Otra", Text: "dos"})
	w.incoming(conv, 2)
	waitFor(t, "cursor past both", func() bool {
		return w.e.Count(`SELECT count(*) FROM email_mailboxes WHERE tenant_id = $1 AND next_uid >= 3`, w.tenant) == 1
	})
	require.Equal(t, 2, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1`, conv))
}

// Three refused logins in a row mark the credentials invalid, so omni stops before the
// provider locks the account; nothing is read after that.
func TestEmail_RefusedLoginsMarkTheCredentialsInvalid(t *testing.T) {
	w := newEmail(t)
	waitFor(t, "first read", func() bool {
		return w.e.Count(`SELECT count(*) FROM email_mailboxes WHERE tenant_id = $1 AND uid_validity > 0`, w.tenant) == 1
	})
	w.srv.SetPassword("otra")
	require.Eventually(t, func() bool {
		return w.e.Count(`SELECT count(*) FROM channel_connections WHERE tenant_id = $1 AND credentials_state = 'invalid'`, w.tenant) == 1
	}, 40*time.Second, 100*time.Millisecond, "credentials invalid")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM email_mailboxes WHERE tenant_id = $1 AND last_error = 'login_refused'`, w.tenant))
}
