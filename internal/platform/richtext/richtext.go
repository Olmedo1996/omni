// Package richtext turns the limited Markdown that agents write (spec 0039, ADR-0048) into
// what each channel understands: WhatsApp's own marks, the HTML subset of Telegram's Bot API,
// HTML for email and plain text for everything else.
//
// The Markdown is limited to bold, italic, strikethrough, inline code, code blocks, lists and
// links. Anything else (headings, quotes, images, raw HTML, tables) comes out as its text, so
// a channel never receives a construct it cannot show. A line break is always a line break:
// chat users press Enter to start a new line, not a new paragraph.
//
// Every function is deterministic and never fails: input that does not parse as Markdown is
// still text.
package richtext

import (
	"html"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Format is how a message body is written.
type Format string

// The formats.
const (
	// FormatText is plain text: what contacts, automations and the API write.
	FormatText Format = "text"
	// FormatMarkdown is the limited Markdown of the composer (spec 0039).
	FormatMarkdown Format = "markdown"
)

// Valid reports whether f is a known format.
func (f Format) Valid() bool { return f == FormatText || f == FormatMarkdown }

var parser = goldmark.New(goldmark.WithExtensions(extension.Strikethrough)).Parser()

// WhatsApp renders md with WhatsApp's marks: *bold*, _italic_, ~strike~, `code`, ```block```.
func WhatsApp(md string) string { return render(md, whatsapp{}) }

// TelegramHTML renders md with the HTML subset that Telegram's Bot API accepts with
// parse_mode HTML: b, i, s, code, pre and a.
func TelegramHTML(md string) string { return render(md, telegram{}) }

// HTML renders md as an HTML fragment for email. The caller still sanitizes it.
func HTML(md string) string { return render(md, htmlStyle{}) }

// Plain renders md without marks: links as "text (url)".
func Plain(md string) string { return render(md, plain{}) }

// style is how one channel writes each construct.
type style interface {
	text(s string) string
	bold(inner string) string
	italic(inner string) string
	strike(inner string) string
	code(s string) string
	block(s string) string
	link(label, dest string) string
	// paragraph joins blocks; item writes one list item with its marker.
	paragraphSep() string
	newline() string
	item(marker, inner string) string
	wrapList(items string, ordered bool) string
}

func render(md string, st style) string {
	src := []byte(md)
	doc := parser.Parse(text.NewReader(src))
	r := renderer{src: src, st: st}
	out := r.blocks(doc)
	return strings.TrimRight(out, "\n")
}

type renderer struct {
	src []byte
	st  style
}

// blocks renders the block children of n, separated as paragraphs.
func (r renderer) blocks(n ast.Node) string {
	var parts []string
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if s := r.block(c); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, r.st.paragraphSep())
}

func (r renderer) block(n ast.Node) string {
	switch n := n.(type) {
	case *ast.Paragraph, *ast.TextBlock, *ast.Heading:
		return r.inlines(n)
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		return r.st.block(strings.TrimRight(r.lines(n), "\n"))
	case *ast.List:
		return r.list(n)
	case *ast.Blockquote:
		return r.blocks(n)
	case *ast.ThematicBreak:
		return r.st.text("---")
	case *ast.HTMLBlock:
		return r.st.text(strings.TrimRight(r.lines(n), "\n"))
	default:
		return r.blocks(n)
	}
}

func (r renderer) list(l *ast.List) string {
	var sb strings.Builder
	i := l.Start
	if i == 0 {
		i = 1
	}
	first := true
	for c := l.FirstChild(); c != nil; c = c.NextSibling() {
		marker := "-"
		if l.IsOrdered() {
			marker = strconv.Itoa(i) + "."
			i++
		}
		if !first {
			sb.WriteString(r.st.newline())
		}
		first = false
		// The parts of one item (its text and any nested list) go on their own lines.
		var parts []string
		for b := c.FirstChild(); b != nil; b = b.NextSibling() {
			if s := r.block(b); s != "" {
				parts = append(parts, s)
			}
		}
		sb.WriteString(r.st.item(marker, strings.Join(parts, r.st.newline())))
	}
	return r.st.wrapList(sb.String(), l.IsOrdered())
}

// lines is the raw text of a block node (code, raw HTML).
func (r renderer) lines(n ast.Node) string {
	var sb strings.Builder
	ls := n.Lines()
	for i := 0; i < ls.Len(); i++ {
		seg := ls.At(i)
		sb.Write(seg.Value(r.src))
	}
	return sb.String()
}

func (r renderer) inlines(n ast.Node) string {
	var sb strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		sb.WriteString(r.inline(c))
	}
	return sb.String()
}

func (r renderer) inline(n ast.Node) string {
	switch n := n.(type) {
	case *ast.Text:
		s := r.st.text(literal(n.Segment.Value(r.src)))
		if n.SoftLineBreak() || n.HardLineBreak() {
			s += r.st.newline()
		}
		return s
	case *ast.String:
		return r.st.text(string(n.Value))
	case *ast.Emphasis:
		inner := r.inlines(n)
		if n.Level >= 2 {
			return r.st.bold(inner)
		}
		return r.st.italic(inner)
	case *east.Strikethrough:
		return r.st.strike(r.inlines(n))
	case *ast.CodeSpan:
		return r.st.code(r.rawInline(n))
	case *ast.Link:
		return r.link(r.inlines(n), string(n.Destination))
	case *ast.AutoLink:
		u := string(n.URL(r.src))
		label := string(n.Label(r.src))
		return r.link(r.st.text(label), u)
	case *ast.Image:
		// Never fetched or shown: the alt text, and the address only when it is safe.
		alt := r.inlines(n)
		if safe(string(n.Destination)) {
			return r.link(alt, string(n.Destination))
		}
		return alt
	case *ast.RawHTML:
		var sb strings.Builder
		for i := 0; i < n.Segments.Len(); i++ {
			seg := n.Segments.At(i)
			sb.Write(seg.Value(r.src))
		}
		return r.st.text(sb.String())
	default:
		return r.inlines(n)
	}
}

// literal is what the text says: escapes and entities resolved, as CommonMark reads them.
func literal(raw []byte) string {
	v := util.UnescapePunctuations(raw)
	v = util.ResolveNumericReferences(v)
	return string(util.ResolveEntityNames(v))
}

// rawInline is the literal text of an inline node (inline code).
func (r renderer) rawInline(n ast.Node) string {
	var sb strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			sb.Write(t.Segment.Value(r.src))
		}
	}
	return sb.String()
}

func (r renderer) link(label, dest string) string {
	if !safe(dest) {
		return label
	}
	return r.st.link(label, dest)
}

// safe reports whether a link address may reach a contact: http, https, mailto and tel only.
func safe(dest string) bool {
	u, err := url.Parse(strings.TrimSpace(dest))
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto", "tel":
		return u.Opaque != "" || u.Path != ""
	}
	return false
}

// sameAddress reports whether the label is the address itself, so it is written once.
func sameAddress(label, dest string) bool {
	l := strings.TrimSpace(label)
	return l == dest || "mailto:"+l == dest || "tel:"+l == dest
}

type whatsapp struct{}

func (whatsapp) text(s string) string             { return s }
func (whatsapp) bold(in string) string            { return wrap("*", in) }
func (whatsapp) italic(in string) string          { return wrap("_", in) }
func (whatsapp) strike(in string) string          { return wrap("~", in) }
func (whatsapp) code(s string) string             { return wrap("`", s) }
func (whatsapp) block(s string) string            { return "```" + s + "```" }
func (whatsapp) paragraphSep() string             { return "\n\n" }
func (whatsapp) newline() string                  { return "\n" }
func (whatsapp) item(m, in string) string         { return m + " " + in }
func (whatsapp) wrapList(s string, _ bool) string { return s }
func (whatsapp) link(label, dest string) string {
	if sameAddress(label, dest) {
		return dest
	}
	return label + " (" + dest + ")"
}

// wrap puts a mark around the text, keeping the spaces outside: WhatsApp ignores "* bold*".
func wrap(mark, in string) string {
	trimmed := strings.TrimSpace(in)
	if trimmed == "" {
		return in
	}
	lead := in[:strings.Index(in, trimmed)]
	trail := in[len(lead)+len(trimmed):]
	return lead + mark + trimmed + mark + trail
}

type telegram struct{}

func (telegram) text(s string) string             { return html.EscapeString(s) }
func (telegram) bold(in string) string            { return "<b>" + in + "</b>" }
func (telegram) italic(in string) string          { return "<i>" + in + "</i>" }
func (telegram) strike(in string) string          { return "<s>" + in + "</s>" }
func (telegram) code(s string) string             { return "<code>" + html.EscapeString(s) + "</code>" }
func (telegram) block(s string) string            { return "<pre>" + html.EscapeString(s) + "</pre>" }
func (telegram) paragraphSep() string             { return "\n\n" }
func (telegram) newline() string                  { return "\n" }
func (telegram) item(m, in string) string         { return html.EscapeString(bullet(m)) + " " + in }
func (telegram) wrapList(s string, _ bool) string { return s }
func (telegram) link(label, dest string) string {
	return `<a href="` + html.EscapeString(dest) + `">` + label + "</a>"
}

// bullet is the marker of an unordered item in channels without lists.
func bullet(m string) string {
	if m == "-" {
		return "•"
	}
	return m
}

type htmlStyle struct{}

func (htmlStyle) text(s string) string     { return html.EscapeString(s) }
func (htmlStyle) bold(in string) string    { return "<strong>" + in + "</strong>" }
func (htmlStyle) italic(in string) string  { return "<em>" + in + "</em>" }
func (htmlStyle) strike(in string) string  { return "<s>" + in + "</s>" }
func (htmlStyle) code(s string) string     { return "<code>" + html.EscapeString(s) + "</code>" }
func (htmlStyle) block(s string) string    { return "<pre>" + html.EscapeString(s) + "</pre>" }
func (htmlStyle) paragraphSep() string     { return "<br><br>" }
func (htmlStyle) newline() string          { return "<br>" }
func (htmlStyle) item(_, in string) string { return "<li>" + in + "</li>" }
func (htmlStyle) wrapList(s string, ordered bool) string {
	s = strings.ReplaceAll(s, "</li><br><li>", "</li><li>")
	if ordered {
		return "<ol>" + s + "</ol>"
	}
	return "<ul>" + s + "</ul>"
}
func (htmlStyle) link(label, dest string) string {
	return `<a href="` + html.EscapeString(dest) + `">` + label + "</a>"
}

type plain struct{}

func (plain) text(s string) string             { return s }
func (plain) bold(in string) string            { return in }
func (plain) italic(in string) string          { return in }
func (plain) strike(in string) string          { return in }
func (plain) code(s string) string             { return s }
func (plain) block(s string) string            { return s }
func (plain) paragraphSep() string             { return "\n\n" }
func (plain) newline() string                  { return "\n" }
func (plain) item(m, in string) string         { return bullet(m) + " " + in }
func (plain) wrapList(s string, _ bool) string { return s }
func (plain) link(label, dest string) string {
	if sameAddress(label, dest) {
		return dest
	}
	return label + " (" + dest + ")"
}
