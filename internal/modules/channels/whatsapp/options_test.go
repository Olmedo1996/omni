package whatsapp_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
)

// Spec 0062: up to 3 options go as reply buttons, more as a list, and the contact's pick
// carries the option's id.
func TestOptions_ButtonsListAndReply(t *testing.T) {
	m, c := newMeta(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"messaging_product":"whatsapp","messages":[{"id":"wamid.NEW"}]}`)
	})
	s := whatsapp.Sender{Graph: c, PhoneNumberID: phoneID, AccessToken: token}
	ctx := context.Background()
	_, err := s.SendOptions(ctx, "5491100000001", "¿Qué necesitas?", []whatsapp.Choice{{ID: "o:a:1", Title: "Ventas"}, {ID: "o:a:2", Title: "Pagos"}}, false, "")
	require.NoError(t, err)
	in := m.bodies[0]["interactive"].(map[string]any)
	require.Equal(t, "button", in["type"])
	buttons := in["action"].(map[string]any)["buttons"].([]any)
	require.Len(t, buttons, 2)
	require.Equal(t, map[string]any{"id": "o:a:1", "title": "Ventas"}, buttons[0].(map[string]any)["reply"])

	_, err = s.SendOptions(ctx, "5491100000001", "Elige", []whatsapp.Choice{{ID: "o:a:1", Title: "Uno", Description: "El primero"}}, true, "Ver opciones")
	require.NoError(t, err)
	in = m.bodies[1]["interactive"].(map[string]any)
	require.Equal(t, "list", in["type"])
	action := in["action"].(map[string]any)
	require.Equal(t, "Ver opciones", action["button"])

	_, err = s.SendOptions(ctx, "5491100000001", "x", []whatsapp.Choice{{ID: "1", Title: "a"}, {ID: "2", Title: "b"}, {ID: "3", Title: "c"}, {ID: "4", Title: "d"}}, false, "")
	require.ErrorIs(t, err, whatsapp.ErrBadChoices, "four buttons do not fit")
	_, err = s.SendOptions(ctx, "5491100000001", "x", []whatsapp.Choice{{ID: "1", Title: "a"}}, true, "")
	require.ErrorIs(t, err, whatsapp.ErrBadChoices, "a list needs its button")
	require.Len(t, m.bodies, 2)

	evs, err := whatsapp.Parse([]byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages",
		"value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"` + phoneID + `"},
		"contacts":[{"profile":{"name":"Ana"},"wa_id":"5491100000001"}],
		"messages":[{"from":"5491100000001","id":"wamid.B1","timestamp":"1765700000","type":"interactive",
		"interactive":{"type":"button_reply","button_reply":{"id":"o:a:2","title":"Pagos"}},"context":{"id":"wamid.NEW"}},
		{"from":"5491100000001","id":"wamid.L1","timestamp":"1765700001","type":"interactive",
		"interactive":{"type":"list_reply","list_reply":{"id":"o:a:1","title":"Uno","description":"El primero"}}}]}}]}]}`))
	require.NoError(t, err)
	require.Len(t, evs, 2)
	require.Equal(t, "Pagos", evs[0].Text)
	require.Equal(t, "o:a:2", evs[0].OptionRef)
	require.Equal(t, "wamid.NEW", evs[0].ReplyTo)
	require.Equal(t, "o:a:1", evs[1].OptionRef)
}

// The fake keeps the options it was sent and plays the contact's tap, for local trials.
func TestOptions_FakeRecordsAndTaps(t *testing.T) {
	fake := whatsapptest.New([]string{token}, whatsapptest.Number{PhoneNumberID: phoneID, BusinessAccountID: wabaID})
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	s := whatsapp.Sender{Graph: whatsapp.NewClient(srv.URL, fakeVers), PhoneNumberID: phoneID, AccessToken: token}
	_, err := s.SendOptions(context.Background(), "5491100000001", "Elige", []whatsapp.Choice{{ID: "o:a:1", Title: "Uno", Description: "El primero"}}, true, "Ver")
	require.NoError(t, err)
	sent := fake.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, "list", sent[0].Interactive)
	require.Equal(t, "Ver", sent[0].ListButton)
	require.Equal(t, []whatsapptest.Choice{{ID: "o:a:1", Title: "Uno", Description: "El primero"}}, sent[0].Choices)

	body := whatsapptest.Webhook(whatsapptest.Number{PhoneNumberID: phoneID}, []whatsapptest.Inbound{{
		WAMID: "wamid.T", From: "5491100000001", Type: "interactive", Choice: "o:a:1", Text: "Uno", FromList: true,
		ReplyTo: sent[0].ID, At: time.Now(),
	}}, nil)
	evs, err := whatsapp.Parse(body)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	require.Equal(t, "o:a:1", evs[0].OptionRef)
	require.Equal(t, "Uno", evs[0].Text)
}
