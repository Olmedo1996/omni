package email

import (
	"regexp"
	"sync"

	"github.com/microcosm-cc/bluemonday"
)

var (
	policyOnce sync.Once
	policy     *bluemonday.Policy
)

// safeStyles are the CSS properties kept in style attributes. None of them can load a URL.
var safeStyles = []string{
	"color", "background-color", "font-family", "font-size", "font-style", "font-weight",
	"text-align", "text-decoration", "line-height", "letter-spacing", "vertical-align",
	"white-space", "width", "max-width", "min-width", "height", "max-height",
	"margin", "margin-top", "margin-right", "margin-bottom", "margin-left",
	"padding", "padding-top", "padding-right", "padding-bottom", "padding-left",
	"border", "border-top", "border-right", "border-bottom", "border-left",
	"border-color", "border-style", "border-width", "border-collapse", "border-spacing", "border-radius",
	"display", "list-style-type", "text-indent", "word-break", "word-wrap", "overflow-wrap",
}

func emailPolicy() *bluemonday.Policy {
	policyOnce.Do(func() {
		p := bluemonday.UGCPolicy()
		p.AllowElements("center", "font", "span", "div", "section", "article", "header", "footer", "hr", "u", "s", "small", "big", "sup", "sub")
		p.AllowAttrs("align", "valign", "width", "height", "bgcolor", "border", "cellpadding", "cellspacing", "colspan", "rowspan").Globally()
		p.AllowAttrs("color", "face", "size").OnElements("font")
		p.AllowAttrs("class").Matching(regexp.MustCompile(`^[a-zA-Z0-9_ -]{1,200}$`)).Globally()
		p.AllowAttrs("type").Matching(regexp.MustCompile(`^cite$`)).OnElements("blockquote")
		p.AllowStyles(safeStyles...).Globally()
		p.AllowURLSchemes("http", "https", "mailto", "cid")
		p.AllowDataURIImages()
		p.RequireParseableURLs(true)
		p.AddTargetBlankToFullyQualifiedLinks(true)
		p.RequireNoReferrerOnLinks(true)
		policy = p
	})
	return policy
}

// Sanitize keeps the safe part of an email's HTML (spec 0035 §5): no scripts, styles
// elements, forms, frames, objects, event handlers or URLs other than http(s), mailto, cid
// and data images; style attributes keep only properties that cannot load anything. The
// browser shows the result in a sandboxed iframe as a second defence.
func Sanitize(h string) string {
	return emailPolicy().Sanitize(h)
}

var remoteImage = regexp.MustCompile(`(?i)<img\b[^>]*\bsrc\s*=\s*["']?\s*https?:`)

func hasRemoteImages(clean string) bool { return remoteImage.MatchString(clean) }
