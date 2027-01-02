//go:build integration

package isolation_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// The server serves exactly the routes of the contract: a route written by hand would
// escape every attack (spec 0005 §5.1).
func TestServedRoutesAreTheContract(t *testing.T) {
	e := testkit.New(t)
	routes, ok := e.Handler.(chi.Routes)
	require.True(t, ok)
	var served []string
	require.NoError(t, chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		served = append(served, method+" "+route)
		return nil
	}))
	// The webhooks of providers are the one route written by hand: the body is the
	// provider's, so it cannot be in the contract. It has no session; the token and the
	// signature authenticate it (spec 0010) and its attacks are in internal/bootstrap.
	// The realtime WebSocket (spec 0013) is the other one: a socket has no JSON contract; it
	// uses the session and the conversations.read permission, and is tested in internal/bootstrap.
	// The GET of the webhook is the provider's URL check (spec 0020, Meta's hub.challenge).
	contract := []string{"POST /webhooks/{provider}/{token}", "GET /webhooks/{provider}/{token}", "GET /api/v1/realtime"}
	// The public API of the web widget (spec 0028 §7) lives on the widget's own origin and
	// its client is the widget, not the dashboard. It has no session: the widget key and the
	// visitor token carry the company, and its attacks (a token of one company against the
	// key of another, a foreign origin) are in internal/modules/webchat.
	contract = append(contract, "OPTIONS /widget/v1/session", "POST /widget/v1/session", "GET /widget/v1/conversation",
		"POST /widget/v1/messages", "PATCH /widget/v1/contact", "POST /widget/v1/identify", "POST /widget/v1/seen",
		"POST /widget/v1/typing", "POST /widget/v1/conversation/resolve", "POST /widget/v1/session/revoke", "GET /widget/v1/ws",
		"POST /widget/v1/uploads", "GET /widget/v1/attachments/{id}/content", "PUT /widget/v1/messages/{id}/reaction",
		"PUT /widget/v1/surveys/{id}")
	// The survey page (spec 0042 §7) has no session: the link's token carries the company and
	// is looked up by its hash inside it; its attacks are in internal/bootstrap.
	contract = append(contract, "GET /api/public/v1/surveys/{token}", "PUT /api/public/v1/surveys/{token}",
		"GET /api/public/v1/unsubscribe/{token}", "POST /api/public/v1/unsubscribe/{token}")
	// A shared link (spec 0074) has no session: its signed token carries the company and the
	// file, and only that file is served; its attacks (an altered token) are in internal/bootstrap.
	contract = append(contract, "GET /api/public/v1/files/{token}")
	// The help center (spec 0049) is HTML for anyone, not JSON for the dashboard. It has no
	// session: the address carries the company and every read runs inside it; its attacks (an
	// article of B under A's address) are in internal/bootstrap.
	contract = append(contract, "GET /help/{slug}", "GET /help/{slug}/c/{category}", "GET /help/{slug}/a/{article}",
		"POST /help/{slug}/a/{article}/vote", "GET /help/{slug}/search", "GET /help/{slug}/sitemap.xml", "GET /help/{slug}/logo")
	// The payment providers' notices (spec 0067 part 2) are like the channels' webhooks: the
	// body is Mercado Pago's or Stripe's, the token carries the company and the signature
	// authenticates it; its attacks are in internal/bootstrap. The thank-you page after paying
	// is plain HTML for the customer and has no session.
	// Bancard gives no link to send in a chat (spec 0068): the customer pays in Bancard's form
	// inside a page of omni, which reads nothing of any company.
	contract = append(contract, "POST /webhooks/payments/{provider}/{token}", "GET /webhooks/payments/done",
		"GET /webhooks/payments/bancard/checkout/{process}")
	for _, op := range realContract(t) {
		contract = append(contract, op.Method+" "+op.Path)
	}
	slices.Sort(served)
	slices.Sort(contract)
	require.Equal(t, contract, served)
}
