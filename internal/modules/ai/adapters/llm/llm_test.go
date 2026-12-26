package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/ai/aitest"
	"github.com/Olmedo1996/omni/internal/modules/ai/app"
	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
)

func reason(t *testing.T, err error) string {
	t.Helper()
	var pe *domain.ProviderError
	require.ErrorAs(t, err, &pe)
	return pe.Reason
}

func TestChatOpenAIAndAnthropic(t *testing.T) {
	fake := aitest.New()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := New(Options{AllowPrivate: true, Timeout: 5 * time.Second})
	msgs := domain.RewriteMessages(domain.DefaultPrompts[domain.PromptFix], "hola mundo")

	a, err := c.Chat(context.Background(), app.Target{Kind: domain.KindOpenAICompatible, BaseURL: srv.URL + "/v1", Key: aitest.Key, Model: "fake-chat"}, msgs, 100)
	require.NoError(t, err)
	assert.Equal(t, "Rewritten: hola mundo", a.Text)
	assert.True(t, a.Reported)
	assert.Positive(t, a.InputTokens)

	a, err = c.Chat(context.Background(), app.Target{Kind: domain.KindAnthropic, BaseURL: srv.URL + "/anthropic/v1", Key: aitest.Key, Model: "fake"}, msgs, 0)
	require.NoError(t, err)
	assert.Equal(t, "Rewritten: hola mundo", a.Text, "the system prompt goes in Anthropic's system field")

	fake.WithoutUsage(true)
	a, err = c.Chat(context.Background(), app.Target{Kind: domain.KindOpenAI, BaseURL: srv.URL + "/v1", Key: aitest.Key, Model: "x"}, msgs, 0)
	require.NoError(t, err)
	assert.False(t, a.Reported)

	e, err := c.Embed(context.Background(), app.Target{Kind: domain.KindOllama, BaseURL: srv.URL + "/v1", Key: aitest.Key, Model: "e"}, []string{"texto", "otro texto"})
	require.NoError(t, err)
	assert.Equal(t, aitest.Dimensions, e.Dimensions)
	require.Len(t, e.Vectors, 2)

	models, err := c.Models(context.Background(), app.Target{Kind: domain.KindGroq, BaseURL: srv.URL + "/v1", Key: aitest.Key})
	require.NoError(t, err)
	assert.Equal(t, []string{"fake-chat", "fake-embedding"}, models)
}

func TestFailuresMapToReasons(t *testing.T) {
	fake := aitest.New()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := New(Options{AllowPrivate: true, Timeout: 500 * time.Millisecond})
	t0 := app.Target{Kind: domain.KindOpenAI, BaseURL: srv.URL + "/v1", Key: aitest.Key, Model: "m"}
	msgs := []domain.Message{{Role: "user", Content: "hi"}}

	bad := t0
	bad.Key = "sk-wrong"
	_, err := c.Chat(context.Background(), bad, msgs, 0)
	assert.Equal(t, domain.ReasonInvalidKey, reason(t, err))

	missing := t0
	missing.Model = "missing"
	_, err = c.Chat(context.Background(), missing, msgs, 0)
	assert.Equal(t, domain.ReasonModelNotFound, reason(t, err))

	for _, tc := range []struct {
		status int
		code   string
		want   string
	}{
		{http.StatusTooManyRequests, "insufficient_quota", domain.ReasonQuota},
		{http.StatusTooManyRequests, "rate_limit_exceeded", domain.ReasonRateLimited},
		{http.StatusPaymentRequired, "", domain.ReasonQuota},
		{http.StatusServiceUnavailable, "", domain.ReasonUnavailable},
		{http.StatusBadRequest, "context_length_exceeded", domain.ReasonBadResponse},
	} {
		fake.Fail(&aitest.Failure{Status: tc.status, Code: tc.code})
		_, err = c.Chat(context.Background(), t0, msgs, 0)
		assert.Equal(t, tc.want, reason(t, err), "%d %s", tc.status, tc.code)
	}
	fake.Fail(nil)

	fake.Delay(2 * time.Second)
	_, err = c.Chat(context.Background(), t0, msgs, 0)
	assert.Equal(t, domain.ReasonTimeout, reason(t, err))
	fake.Delay(0)

	_, err = c.Embed(context.Background(), app.Target{Kind: domain.KindDeepSeek, Model: "x"}, []string{"t"})
	assert.Equal(t, domain.ReasonModelNotFound, reason(t, err), "DeepSeek makes no embeddings")
}

func TestPrivateNetworkIsRefused(t *testing.T) {
	srv := httptest.NewServer(aitest.New())
	defer srv.Close()
	c := New(Options{})
	_, err := c.Models(context.Background(), app.Target{Kind: domain.KindOllama, BaseURL: srv.URL + "/v1"})
	assert.Equal(t, domain.ReasonPrivateNetwork, reason(t, err))
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.invalid/steal", http.StatusFound)
	}))
	defer srv.Close()
	c := New(Options{AllowPrivate: true})
	_, err := c.Models(context.Background(), app.Target{Kind: domain.KindOpenAI, BaseURL: srv.URL, Key: "k"})
	assert.Equal(t, domain.ReasonBadResponse, reason(t, err))
}

func TestTranscribe(t *testing.T) {
	fake := aitest.New()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := New(Options{AllowPrivate: true, Timeout: 5 * time.Second})
	t0 := app.Target{Kind: domain.KindOpenAICompatible, BaseURL: srv.URL + "/v1", Key: aitest.Key, Model: "fake-whisper"}
	body := strings.Repeat("a", 4500)

	a, err := c.Transcribe(context.Background(), t0, app.AudioFile{Body: strings.NewReader(body), Filename: "nota.ogg", ContentType: "audio/ogg", Size: int64(len(body))})
	require.NoError(t, err)
	assert.Equal(t, "Transcripción: 4500 bytes", a.Text, "the whole file is sent as multipart")
	assert.Equal(t, "es", a.Language)
	assert.Equal(t, 2, a.AudioSeconds)
	assert.True(t, a.Reported)

	bad := t0
	bad.Key = "sk-wrong"
	_, err = c.Transcribe(context.Background(), bad, app.AudioFile{Body: strings.NewReader("x"), Filename: "n.ogg", ContentType: "audio/ogg", Size: 1})
	assert.Equal(t, domain.ReasonInvalidKey, reason(t, err))
}
