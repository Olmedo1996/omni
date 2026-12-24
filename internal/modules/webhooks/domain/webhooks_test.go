package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/webhooks/domain"
)

func TestNormalize(t *testing.T) {
	inbox := uuid.New()
	in, verr := domain.Input{
		Name: "  CRM ", URL: " https://hooks.example.com/omni ", Events: []string{domain.EventMessageCreated, domain.EventConversationCreated},
		InboxIDs: []uuid.UUID{inbox, inbox, uuid.Nil},
	}.Normalize(false)
	require.Nil(t, verr)
	assert.Equal(t, "CRM", in.Name)
	assert.Equal(t, "https://hooks.example.com/omni", in.URL)
	assert.Equal(t, []string{domain.EventConversationCreated, domain.EventMessageCreated}, in.Events)
	assert.Equal(t, []uuid.UUID{inbox}, in.InboxIDs)

	_, verr = domain.Input{Name: "", URL: "ftp://x", Events: nil}.Normalize(false)
	require.NotNil(t, verr)
	assert.ElementsMatch(t, []domain.FieldError{{"name", "required"}, {"url", "invalid"}, {"events", "required"}}, verr.Fields)

	_, verr = domain.Input{Name: "x", URL: "https://a.example", Events: []string{"nope"}}.Normalize(false)
	require.NotNil(t, verr)
	assert.Contains(t, verr.Fields, domain.FieldError{Field: "events", Code: "unknown"})

	_, verr = domain.Input{Name: strings.Repeat("a", 81), URL: "https://a.example", Events: domain.Events}.Normalize(false)
	require.NotNil(t, verr)
	assert.Equal(t, []domain.FieldError{{"name", "too_long"}}, verr.Fields)
}

func TestCheckURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://hooks.example.com/x":   "",
		"http://203.0.113.7:8080/x":     "",
		"":                              "required",
		"hooks.example.com":             "invalid",
		"https://user:pw@example.com/":  "invalid",
		"http://localhost:9000/":        "private_network",
		"http://127.0.0.1/":             "private_network",
		"http://10.1.2.3/":              "private_network",
		"http://[::1]/":                 "private_network",
		"http://169.254.169.254/latest": "private_network",
		"http://db.internal/":           "private_network",
	} {
		assert.Equal(t, want, domain.CheckURL(raw, false), raw)
	}
	assert.Equal(t, "", domain.CheckURL("http://127.0.0.1:9000/", true))
}

func TestSignature(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	body := `{"event":"message.created"}`
	h := domain.SignatureHeader(at, body, "whsec_new", "whsec_old")
	assert.True(t, strings.HasPrefix(h, "t=1800000000,v1="))
	assert.Equal(t, 2, strings.Count(h, "v1="))
	assert.True(t, domain.Verify(h, body, "whsec_new", at.Add(time.Minute), 5*time.Minute))
	assert.True(t, domain.Verify(h, body, "whsec_old", at, 5*time.Minute))
	assert.False(t, domain.Verify(h, body, "whsec_other", at, 5*time.Minute))
	assert.False(t, domain.Verify(h, body+" ", "whsec_new", at, 5*time.Minute))
	assert.False(t, domain.Verify(h, body, "whsec_new", at.Add(6*time.Minute), 5*time.Minute), "an old timestamp is refused")
	// Same input, same signature: the receiver can recompute it.
	assert.Equal(t, domain.Sign("k", 1, "b"), domain.Sign("k", 1, "b"))
}

func TestRetries(t *testing.T) {
	at := time.Unix(0, 0)
	var total time.Duration
	for n := 1; n <= 6; n++ {
		next, ok := domain.NextAttempt(n, at, false)
		require.True(t, ok)
		total += next.Sub(at)
	}
	assert.InDelta(t, 21.0, total.Hours(), 0.7)
	_, ok := domain.NextAttempt(7, at, false)
	assert.False(t, ok, "after the sixth retry the delivery fails")
	_, ok = domain.NextAttempt(1, at, true)
	assert.False(t, ok, "a test gets one try")
}

func TestHears(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	w := domain.Webhook{Status: domain.StatusActive, Events: []string{domain.EventMessageCreated}, InboxIDs: []uuid.UUID{a}}
	assert.True(t, w.Hears(domain.EventMessageCreated, a))
	assert.False(t, w.Hears(domain.EventMessageCreated, b))
	assert.False(t, w.Hears(domain.EventContactCreated, uuid.Nil))
	w.Events = append(w.Events, domain.EventContactCreated)
	assert.True(t, w.Hears(domain.EventContactCreated, uuid.Nil), "a contact has no inbox")
	w.Status = domain.StatusPaused
	assert.False(t, w.Hears(domain.EventMessageCreated, a))
}

func TestSecretAndShortError(t *testing.T) {
	s, err := domain.NewSecret()
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(s, domain.SecretPrefix))
	assert.Len(t, s, len(domain.SecretPrefix)+43)
	assert.Len(t, []rune(domain.ShortError(strings.Repeat("é", 300))), domain.MaxErrorLen)
	assert.Equal(t, "a b", domain.ShortError(" a\n b "))
}
