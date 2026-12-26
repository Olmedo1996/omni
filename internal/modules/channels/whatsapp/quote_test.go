package whatsapp_test

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
)

// Spec 0055: a reply of the contact carries the wamid it answers, and omni's reply sends it
// as context.
func TestQuote_ContextInAndOut(t *testing.T) {
	evs, err := whatsapp.Parse([]byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages",
		"value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"` + phoneID + `"},
		"contacts":[{"profile":{"name":"Ana"},"wa_id":"5491100000001"}],
		"messages":[{"from":"5491100000001","id":"wamid.R1","timestamp":"1765700000","type":"text","text":{"body":"esa"},
		"context":{"from":"15550000000","id":"wamid.ORIG"}},
		{"from":"5491100000001","id":"wamid.F1","timestamp":"1765700001","type":"text","text":{"body":"reenviado"},
		"context":{"forwarded":true}}]}}]}]}`))
	require.NoError(t, err)
	require.Len(t, evs, 2)
	require.Equal(t, "wamid.ORIG", evs[0].ReplyTo)
	require.Empty(t, evs[1].ReplyTo, "a forward quotes nothing")

	m, c := newMeta(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"messaging_product":"whatsapp","messages":[{"id":"wamid.NEW"}]}`)
	})
	s := whatsapp.Sender{Graph: c, PhoneNumberID: phoneID, AccessToken: token, ReplyTo: "wamid.R1"}
	_, err = s.SendText(context.Background(), "5491100000001", "sí, esa")
	require.NoError(t, err)
	require.Equal(t, map[string]any{"message_id": "wamid.R1"}, m.bodies[0]["context"])
	s.ReplyTo = ""
	_, err = s.SendText(context.Background(), "5491100000001", "otra")
	require.NoError(t, err)
	require.NotContains(t, m.bodies[1], "context")
}
