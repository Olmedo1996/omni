package richtext_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Olmedo1996/omni/internal/platform/richtext"
)

func TestWhatsApp(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"plain", "Hola", "Hola"},
		{"line breaks stay line breaks (chatwoot#13348)", "Hola\nsegunda línea\n\ntercera", "Hola\nsegunda línea\n\ntercera"},
		{"bold and italic", "**pedido** listo, _gracias_", "*pedido* listo, _gracias_"},
		{"star italic", "*urgente*", "_urgente_"},
		{"strike", "~~viejo~~ nuevo", "~viejo~ nuevo"},
		{"code", "el código `A-12`", "el código `A-12`"},
		{"code block", "```\nlínea 1\nlínea 2\n```", "```línea 1\nlínea 2```"},
		{"bullets", "- uno\n- dos", "- uno\n- dos"},
		{"numbers", "1. uno\n2. dos", "1. uno\n2. dos"},
		{"numbered from 3", "3. tres\n4. cuatro", "3. tres\n4. cuatro"},
		{"nested list", "- uno\n  - uno.a\n- dos", "- uno\n- uno.a\n- dos"},
		{"link", "[la tienda](https://ejemplo.com/a)", "la tienda (https://ejemplo.com/a)"},
		{"autolink", "<https://ejemplo.com>", "https://ejemplo.com"},
		{"bare url at the end of a line (chatwoot#15731)", "mira https://ejemplo.com/x\nsigue", "mira https://ejemplo.com/x\nsigue"},
		{"unsafe link keeps the text", "[clic](javascript:alert(1))", "clic"},
		{"broken image does not fail (chatwoot#16069)", "![foto](::nada)", "foto"},
		{"escaped marks lose the backslash", `precio \*especial\*`, "precio *especial*"},
		{"heading is its text", "# Título\ntexto", "Título\n\ntexto"},
		{"raw html is text", "<b>hola</b>", "<b>hola</b>"},
		{"entity", "a &amp; b", "a & b"},
		{"intraword underscore", "archivo_final_v2.pdf", "archivo_final_v2.pdf"},
		{"spaces stay outside the marks", "** hola **", "** hola **"},
		{"empty", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { assert.Equal(t, c.want, richtext.WhatsApp(c.in)) })
	}
}

func TestTelegramHTML(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"escapes", "1 < 2 & 3 > 2", "1 &lt; 2 &amp; 3 &gt; 2"},
		{"marks", "**a** _b_ ~~c~~ `d<e`", "<b>a</b> <i>b</i> <s>c</s> <code>d&lt;e</code>"},
		{"block", "```\nx < y\n```", "<pre>x &lt; y</pre>"},
		{"link", `[ver](https://ejemplo.com/?a=1&b="2")`, `<a href="https://ejemplo.com/?a=1&amp;b=&#34;2&#34;">ver</a>`},
		{"list", "- uno\n- dos", "• uno\n• dos"},
		{"line breaks", "a\nb", "a\nb"},
		{"raw html is escaped", "<script>x</script>", "&lt;script&gt;x&lt;/script&gt;"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { assert.Equal(t, c.want, richtext.TelegramHTML(c.in)) })
	}
}

func TestHTML(t *testing.T) {
	assert.Equal(t, "<strong>Hola</strong><br>dos<br><br><ul><li>a</li><li>b</li></ul>", richtext.HTML("**Hola**\ndos\n\n- a\n- b"))
	assert.Equal(t, "<ol><li>a</li><li>b</li></ol>", richtext.HTML("1. a\n2. b"))
	assert.Equal(t, `<a href="mailto:ana@ejemplo.com">escribe</a>`, richtext.HTML("[escribe](mailto:ana@ejemplo.com)"))
	assert.Equal(t, "&lt;img src=x onerror=alert(1)&gt;", richtext.HTML("<img src=x onerror=alert(1)>"))
}

func TestPlain(t *testing.T) {
	assert.Equal(t, "Hola equipo\n\n• uno\n• dos\n\nver la guía (https://ejemplo.com)",
		richtext.Plain("**Hola** _equipo_\n\n- uno\n- dos\n\n[ver la guía](https://ejemplo.com)"))
}

func TestFormat(t *testing.T) {
	assert.True(t, richtext.FormatText.Valid())
	assert.True(t, richtext.FormatMarkdown.Valid())
	assert.False(t, richtext.Format("html").Valid())
}
