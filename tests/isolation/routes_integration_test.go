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
	for _, op := range realContract(t) {
		contract = append(contract, op.Method+" "+op.Path)
	}
	slices.Sort(served)
	slices.Sort(contract)
	require.Equal(t, contract, served)
}
