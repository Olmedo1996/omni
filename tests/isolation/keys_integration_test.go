//go:build integration

package isolation_test

import (
	"context"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Olmedo1996/omni/internal/modules/audit"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/ai"
	"github.com/Olmedo1996/omni/internal/modules/analytics"
	"github.com/Olmedo1996/omni/internal/modules/attachments"
	"github.com/Olmedo1996/omni/internal/modules/attributes"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/privacy"
	"github.com/Olmedo1996/omni/internal/modules/search"
	"github.com/Olmedo1996/omni/internal/modules/sso"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/modules/views"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/isolation"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// allowedKey is a rate limit counter (the library prefixes "rate:" to our "rl:"), or a key
// of one company.
var allowedKey = regexp.MustCompile(`^(rate:rl:|t:[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}:)`)

// badKeys are the keys that two companies could share.
func badKeys(keys []string) []string {
	var out []string
	for _, k := range keys {
		if !allowedKey.MatchString(k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

func TestBadKeys(t *testing.T) {
	tenant := id.New().String()
	require.Equal(t, []string{"cache:members", "rl:login_ip:abc", "t:acme:members"},
		badKeys([]string{"rate:rl:ip:abc", "t:" + tenant + ":members", "cache:members", "t:acme:members", "rl:login_ip:abc"}))
}

// Acceptance criterion 9: after every operation has run, no Valkey key can collide
// between companies (spec 0005 §5.5).
func TestValkeyKeys(t *testing.T) {
	w := newWorld(t)
	ops := declared()

	// The sessions are prepared before Valkey, so their logins do not spend any limit.
	contract := realContract(t)
	clients := map[string]*testkit.Client{}
	companies := map[string]isolation.Company{}
	for _, co := range contract {
		companies[co.ID] = w.NewA()
		if ops[co.ID].Class == isolation.Public {
			clients[co.ID] = w.Env.Anon()
		} else {
			clients[co.ID] = w.Admin(companies[co.ID])
		}
	}
	w.Env.WithValkey()

	// Counters can expire in a second: read the keys after every request.
	seen := map[string]bool{}
	for _, co := range contract {
		r := newRequest(co, ops[co.ID], companies[co.ID])
		r.path = pathParameter.ReplaceAllStringFunc(r.path, func(string) string { return uuid.NewString() })
		rec := r.send(t, clients[co.ID])
		require.Less(t, rec.Code, http.StatusInternalServerError, "%s: %s", co.ID, rec.Body)
		require.NotEqual(t, http.StatusTooManyRequests, rec.Code, co.ID)
		if ops[co.ID].Class == isolation.Tenant {
			// A key written only when the operation succeeds would not be seen otherwise.
			require.True(t, is2xx(rec.Code), "%s: %d %s", co.ID, rec.Code, rec.Body)
		}

		iter := w.Env.Valkey.Scan(context.Background(), 0, "*", 100).Iterator()
		for key := range iter.Vals(context.Background()) {
			seen[key] = true
		}
		require.NoError(t, iter.Err())
	}
	keys := slices.Sorted(maps.Keys(seen))
	require.Empty(t, badKeys(keys))

	// Every policy wrote its counter: the limiter fails open, so without this a broken
	// Valkey would leave nothing to judge.
	policies := map[string]bool{}
	for _, k := range keys {
		if rest, ok := strings.CutPrefix(k, "rate:rl:"); ok {
			policies[rest[:strings.LastIndex(rest, ":")]] = true
		}
	}
	// The shared links of spec 0074 are a public route without a session, which the operations
	// here never call (like the survey and unsubscribe pages); their tests are in bootstrap.
	attachmentPolicies := attachments.RateLimits()
	delete(attachmentPolicies, attachments.PolicyShared)
	expected := slices.Concat([]string{"ip"},
		slices.Collect(maps.Keys(identity.RateLimits())), slices.Collect(maps.Keys(tenancy.RateLimits())), slices.Collect(maps.Keys(inboxes.RateLimits())), slices.Collect(maps.Keys(contacts.RateLimits())), slices.Collect(maps.Keys(sso.RateLimits())), slices.Collect(maps.Keys(attachmentPolicies)), slices.Collect(maps.Keys(search.RateLimits())), slices.Collect(maps.Keys(analytics.RateLimits())), slices.Collect(maps.Keys(attributes.RateLimits())), slices.Collect(maps.Keys(views.RateLimits())), slices.Collect(maps.Keys(audit.RateLimits())), slices.Collect(maps.Keys(ai.RateLimits())), slices.Collect(maps.Keys(privacy.RateLimits())))
	require.ElementsMatch(t, expected, slices.Collect(maps.Keys(policies)))
}
