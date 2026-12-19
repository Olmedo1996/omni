package http_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	webchathttp "github.com/Olmedo1996/omni/internal/modules/webchat/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

func TestIsBot(t *testing.T) {
	require.True(t, webchathttp.IsBot("Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"))
	require.True(t, webchathttp.IsBot("facebookexternalhit/1.1"))
	require.True(t, webchathttp.IsBot(""))
	require.False(t, webchathttp.IsBot("Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/120.0 Safari/537.36"))
	require.False(t, webchathttp.IsBot("Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:121.0) Gecko/20100101 Firefox/121.0"))
}

func TestBrowser(t *testing.T) {
	require.Equal(t, "Firefox, Windows", webchathttp.Browser("Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:121.0) Gecko/20100101 Firefox/121.0"))
	require.Equal(t, "Safari, iOS", webchathttp.Browser("Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1"))
	require.Equal(t, "Edge, macOS", webchathttp.Browser("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36 Edg/120.0"))
	require.Equal(t, "Other", webchathttp.Browser("curl/8.0"))
}

func TestFramePolicy(t *testing.T) {
	p := webchathttp.FramePolicy("https://shop.example.com:*", "https://widget.example.com")
	require.Contains(t, p, "frame-ancestors https://shop.example.com:*")
	require.Contains(t, p, "connect-src 'self' wss://widget.example.com")
	require.Contains(t, p, "script-src 'self'")
	// Spec 0029: pictures of the conversation load with the visitor's token and show as blob URLs.
	require.Contains(t, p, "img-src 'self' data: blob:")
}

func TestToHTTP(t *testing.T) {
	cases := map[error]struct {
		status int
		code   string
	}{
		domain.ErrBadKey:           {http.StatusUnauthorized, "session_invalid"},
		domain.ErrIdentityRequired: {http.StatusUnauthorized, "identity_required"},
		domain.ErrOriginNotAllowed: {http.StatusForbidden, "origin_not_allowed"},
		domain.ErrDisabled:         {http.StatusForbidden, "widget_disabled"},
		domain.ErrNotFound:         {http.StatusNotFound, "conversation_not_found"},
	}
	for in, want := range cases {
		var he *httpx.Error
		require.True(t, errors.As(webchathttp.ToHTTP(in), &he), in.Error())
		require.Equal(t, want.status, he.Status)
		require.Equal(t, want.code, he.Code)
	}
	var he *httpx.Error
	ve := &domain.ValidationError{Fields: []domain.FieldError{{Field: "body", Code: domain.CodeTooLong}}}
	require.True(t, errors.As(webchathttp.ToHTTP(ve), &he))
	require.Equal(t, http.StatusUnprocessableEntity, he.Status)
	require.Equal(t, "body", he.Fields[0].Field)
}

func TestSnippet(t *testing.T) {
	s := webchathttp.Snippet("https://widget.example.com", "abc</script>")
	require.Contains(t, s, `"https://widget.example.com"`)
	require.Contains(t, s, `/widget/sdk.js`)
	require.NotContains(t, s, "abc</script>", "a key must never close the script tag")
	require.Equal(t, 1, strings.Count(s, "</script>"))
}
