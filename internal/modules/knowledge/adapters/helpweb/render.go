package helpweb

import (
	"bytes"
	"html/template"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// md turns the Markdown of an article into HTML. Raw HTML in the article is escaped, not
// passed (goldmark's default), and the sanitizer below runs on the result anyway.
var md = goldmark.New(goldmark.WithExtensions(extension.GFM))

// policy is what a public article may hold (spec 0049 §5, the sanitizer of ADR-0046): text
// formatting, lists, tables, code, links and images, and nothing that runs, submits or styles.
// Links to other sites open in a new tab with rel noopener and nofollow.
var policy = func() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowURLSchemes("https", "http", "mailto")
	p.RequireNoFollowOnLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	p.RequireNoReferrerOnFullyQualifiedLinks(true)
	return p
}()

// Article renders the Markdown body of a public article as safe HTML.
func Article(body string) template.HTML {
	var buf bytes.Buffer
	if err := md.Convert([]byte(body), &buf); err != nil {
		return template.HTML(template.HTMLEscapeString(body)) //nolint:gosec // escaped
	}
	return template.HTML(policy.SanitizeBytes(buf.Bytes())) //nolint:gosec // sanitized above
}

// Plain renders the Markdown of an excerpt as text: what a list shows under a title.
func Plain(body string) string {
	return bluemonday.StrictPolicy().Sanitize(string(Article(body)))
}
