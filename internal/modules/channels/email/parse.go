package email

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	netmail "net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	_ "github.com/emersion/go-message/charset" // registers the character sets mail uses
	"github.com/emersion/go-message/mail"
)

// Limits of what is kept of a message.
const (
	MaxSubject     = 998
	MaxHeaderID    = 998
	MaxReferences  = 100
	MaxRecipients  = 50
	MaxTextBytes   = 1 << 20 // a text or HTML part read for the body
	MaxHTMLStored  = 1 << 20 // sanitized HTML over this is dropped (the text remains)
	MaxBodyRunes   = 20000   // what a message's text can hold (messages.body)
	MaxAttachments = 10
)

// OwnIDPrefix starts the Message-ID of every mail omni sends (see MessageIDFor). A message
// with it in INBOX is our own (a copy or a loop) and is not taken as the contact's.
const OwnIDPrefix = "omni."

// Address is a parsed mailbox.
type Address struct{ Name, Address string }

// Part is a file of a message, found by its position in the walk of the MIME tree.
type Part struct {
	Index     int
	Filename  string
	MimeType  string
	Size      int64
	ContentID string
	Inline    bool
}

// Parsed is what omni keeps of a raw message.
type Parsed struct {
	MessageID       string
	InReplyTo       string
	References      []string
	Subject         string
	From            Address
	To, Cc          []string
	Date            time.Time
	Text            string // the whole plain text (or the HTML turned into text)
	Reply           string // Text without the quoted part
	HTML            string // sanitized; "" when the message has none or it was too large
	HasRemoteImages bool
	AutoReply       bool
	Bounce          bool
	Own             bool
	Parts           []Part
}

// ErrNoSender means the message has no usable From address.
var ErrNoSender = errors.New("email: message without sender")

// Parse reads a raw RFC 5322 message. It fails only when the message cannot be read at all
// or has no sender; anything else (a broken part, an unknown charset) is skipped.
func Parse(raw []byte) (Parsed, error) {
	r, err := mail.CreateReader(bytes.NewReader(raw))
	if err != nil && r == nil {
		return Parsed{}, fmt.Errorf("email: parse: %w", err)
	}
	h := r.Header
	var p Parsed
	if id, err := h.MessageID(); err == nil {
		p.MessageID = cutRunes(id, MaxHeaderID)
	}
	if ids, err := h.MsgIDList("In-Reply-To"); err == nil && len(ids) > 0 {
		p.InReplyTo = cutRunes(ids[0], MaxHeaderID)
	}
	if ids, err := h.MsgIDList("References"); err == nil {
		for _, id := range ids {
			if id != "" && len(p.References) < MaxReferences {
				p.References = append(p.References, cutRunes(id, MaxHeaderID))
			}
		}
	}
	if s, err := h.Subject(); err == nil {
		p.Subject = cutRunes(cleanLine(s), MaxSubject)
	} else {
		p.Subject = cutRunes(cleanLine(h.Get("Subject")), MaxSubject)
	}
	from, err := h.AddressList("From")
	if err != nil || len(from) == 0 || from[0].Address == "" {
		if a, perr := netmail.ParseAddress(h.Get("From")); perr == nil {
			from = []*mail.Address{{Name: a.Name, Address: a.Address}}
		} else {
			return Parsed{}, ErrNoSender
		}
	}
	p.From = Address{Name: cutRunes(cleanLine(from[0].Name), 255), Address: strings.ToLower(from[0].Address)}
	p.To = addresses(h, "To")
	p.Cc = addresses(h, "Cc")
	if d, err := h.Date(); err == nil {
		p.Date = d.UTC()
	}
	p.AutoReply = isAutoReply(h)
	p.Bounce = isBounce(h, p.From.Address)
	p.Own = strings.HasPrefix(p.MessageID, OwnIDPrefix)

	var text, htmlBody string
	index := 0
	for {
		part, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			break // a broken part ends the walk; what was read is kept
		}
		index++
		switch ph := part.Header.(type) {
		case *mail.InlineHeader:
			ct, params, _ := ph.ContentType()
			switch {
			case ct == "text/plain" && text == "":
				text = readText(part.Body)
				continue
			case ct == "text/html" && htmlBody == "":
				htmlBody = readText(part.Body)
				continue
			case strings.HasPrefix(ct, "text/"):
				continue
			}
			name := params["name"]
			_, dparams, _ := ph.ContentDisposition()
			if n := dparams["filename"]; n != "" {
				name = n
			}
			p.addPart(index, name, ct, strings.Trim(ph.Get("Content-Id"), "<> "), true, part.Body)
		case *mail.AttachmentHeader:
			ct, _, _ := ph.ContentType()
			name, _ := ph.Filename()
			p.addPart(index, name, ct, strings.Trim(ph.Get("Content-Id"), "<> "), false, part.Body)
		}
	}
	if htmlBody != "" {
		clean := Sanitize(htmlBody)
		if len(clean) <= MaxHTMLStored {
			p.HTML = clean
			p.HasRemoteImages = hasRemoteImages(clean)
		}
		if text == "" {
			text = HTMLToText(htmlBody)
		}
	}
	p.Text = strings.TrimSpace(normalizeNewlines(text))
	p.Reply = TrimReply(p.Text)
	return p, nil
}

func (p *Parsed) addPart(index int, name, ct, cid string, inline bool, body io.Reader) {
	if len(p.Parts) >= MaxAttachments {
		return
	}
	n, _ := io.Copy(io.Discard, io.LimitReader(body, MaxMessageBytes))
	if ct == "" {
		ct = "application/octet-stream"
	}
	name = cutRunes(cleanLine(name), 255)
	if name == "" {
		if exts, _ := mime.ExtensionsByType(ct); len(exts) > 0 {
			name = fmt.Sprintf("file-%d%s", index, exts[0])
		} else {
			name = fmt.Sprintf("file-%d", index)
		}
	}
	p.Parts = append(p.Parts, Part{Index: index, Filename: name, MimeType: ct, Size: n, ContentID: cutRunes(cid, 255), Inline: inline})
}

// ExtractPart returns the body of the part at index (as Parse numbered it) of raw.
func ExtractPart(raw []byte, index int) ([]byte, string, error) {
	r, err := mail.CreateReader(bytes.NewReader(raw))
	if err != nil && r == nil {
		return nil, "", fmt.Errorf("email: parse: %w", err)
	}
	i := 0
	for {
		part, err := r.NextPart()
		if err != nil {
			return nil, "", errors.New("email: part not found")
		}
		i++
		if i != index {
			continue
		}
		var ct string
		switch ph := part.Header.(type) {
		case *mail.InlineHeader:
			ct, _, _ = ph.ContentType()
		case *mail.AttachmentHeader:
			ct, _, _ = ph.ContentType()
		}
		b, err := io.ReadAll(io.LimitReader(part.Body, MaxMessageBytes))
		return b, ct, err
	}
}

func addresses(h mail.Header, key string) []string {
	list, err := h.AddressList(key)
	if err != nil {
		return nil
	}
	var out []string
	for _, a := range list {
		if a.Address != "" && len(out) < MaxRecipients {
			out = append(out, strings.ToLower(a.Address))
		}
	}
	return out
}

func readText(r io.Reader) string {
	b, _ := io.ReadAll(io.LimitReader(r, MaxTextBytes))
	return strings.ToValidUTF8(string(b), "")
}

// isAutoReply reports an automatic answer: RFC 3834's Auto-Submitted, and the headers
// Microsoft and others add to out-of-office and list mail.
func isAutoReply(h mail.Header) bool {
	if v := strings.ToLower(strings.TrimSpace(h.Get("Auto-Submitted"))); v != "" && v != "no" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(h.Get("X-Autoreply")), "yes") || h.Get("X-Autorespond") != "" {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(h.Get("Precedence"))) {
	case "auto_reply", "bulk", "junk", "list":
		return true
	}
	return strings.Contains(strings.ToLower(h.Get("X-Auto-Response-Suppress")), "oof") && h.Get("Thread-Topic") == ""
}

func isBounce(h mail.Header, from string) bool {
	ct, params, _ := h.ContentType()
	if ct == "multipart/report" && strings.EqualFold(params["report-type"], "delivery-status") {
		return true
	}
	if h.Get("X-Failed-Recipients") != "" {
		return true
	}
	local, _, _ := strings.Cut(from, "@")
	return local == "mailer-daemon" || local == "postmaster"
}

var replyMarkers = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^\s*on\s.+wrote:\s*$`),
	regexp.MustCompile(`(?i)^\s*el\s.+escribi[oó]:\s*$`),
	regexp.MustCompile(`(?i)^\s*le\s.+a\s+[ée]crit\s*:\s*$`),
	regexp.MustCompile(`(?i)^\s*am\s.+schrieb.*:\s*$`),
	regexp.MustCompile(`(?i)^\s*em\s.+escreveu:\s*$`),
	regexp.MustCompile(`(?i)^\s*-{2,}\s*(original message|mensaje original|forwarded message|mensaje reenviado|message d'origine)\s*-{2,}\s*$`),
	regexp.MustCompile(`^\s*_{10,}\s*$`),
}

var (
	outlookFrom = regexp.MustCompile(`(?i)^\s*\*?(from|de):\*?\s+\S`)
	outlookNext = regexp.MustCompile(`(?i)^\s*\*?(sent|enviado|date|fecha|to|para):\*?\s+`)
)

// TrimReply returns text without the quoted part of a reply: from the first "On … wrote:"
// line (in the languages mail programs use), an Outlook header block or an original-message
// separator on, and without a final block of "> " lines. When nothing is left it returns
// text unchanged (the whole message was a quote).
func TrimReply(text string) string {
	lines := strings.Split(text, "\n")
	cut := len(lines)
	for i, l := range lines {
		if matchAny(l) || (i+1 < len(lines) && matchAny(l+" "+lines[i+1]) && !matchAny(lines[i+1])) {
			cut = i
			break
		}
		if outlookFrom.MatchString(l) && i+1 < len(lines) && outlookNext.MatchString(lines[i+1]) {
			cut = i
			break
		}
	}
	lines = lines[:cut]
	// A final block of quoted lines (and blank lines around it).
	end := len(lines)
	for end > 0 && (strings.HasPrefix(strings.TrimSpace(lines[end-1]), ">") || strings.TrimSpace(lines[end-1]) == "") {
		end--
	}
	out := strings.TrimSpace(strings.Join(lines[:end], "\n"))
	if out == "" {
		return text
	}
	return out
}

func matchAny(l string) bool {
	for _, re := range replyMarkers {
		if re.MatchString(l) {
			return true
		}
	}
	return false
}

// BodyFor cuts a text to what a message can hold.
func BodyFor(s string) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= MaxBodyRunes {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:MaxBodyRunes-1])) + "…"
}

func normalizeNewlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func cleanLine(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' {
			return ' '
		}
		if r < 0x20 {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

var (
	blockTags = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/tr|/li|/h[1-6]|/blockquote)\b[^>]*>`)
	anyTag    = regexp.MustCompile(`(?s)<[^>]*>`)
	dropBlock = regexp.MustCompile(`(?is)<(style|script|head|title)\b.*?</(style|script|head|title)\s*>`)
	spaces    = regexp.MustCompile(`[ \t\x{00a0}]+`)
	blankRuns = regexp.MustCompile(`\n{3,}`)
)

// HTMLToText turns an HTML body into plain text for the list, notifications and search.
func HTMLToText(h string) string {
	s := dropBlock.ReplaceAllString(h, "")
	s = blockTags.ReplaceAllString(s, "\n")
	s = anyTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(normalizeNewlines(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(spaces.ReplaceAllString(l, " "))
	}
	return strings.TrimSpace(blankRuns.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}
