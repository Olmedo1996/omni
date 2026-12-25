package helpweb

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestArticle_SanitizesTheMarkdown(t *testing.T) {
	out := string(Article("# Título\n\n**negrita** <script>alert(1)</script> <iframe src=x></iframe>\n\n" +
		"[externo](https://example.com) [js](javascript:alert(1)) <form><input></form>\n\n| a | b |\n|---|---|\n| 1 | 2 |"))
	require.Contains(t, out, "<strong>negrita</strong>")
	require.Contains(t, out, "<table>")
	for _, bad := range []string{"<script", "<iframe", "<form", "<input", "javascript:"} {
		require.NotContains(t, out, bad)
	}
	require.Contains(t, out, `rel="nofollow noreferrer noopener"`)
	require.Contains(t, out, `target="_blank"`)
	require.Equal(t, "Hola mundo", strings.TrimSpace(Plain("Hola **mundo**")))
}

func TestOnBrand(t *testing.T) {
	require.Equal(t, "#ffffff", string(onBrand("#0e7490")), "white on a dark color")
	require.Equal(t, "#0f172a", string(onBrand("#fde68a")), "dark on a light color")
}

func TestAfterSlug(t *testing.T) {
	require.Equal(t, "/a/envios", afterSlug("/help/viejo/a/envios"))
	require.Empty(t, afterSlug("/help/viejo"))
}
