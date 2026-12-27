package email

import (
	"context"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
	"time"

	gomail "github.com/wneessen/go-mail"
)

// MaxThreadRefs bounds the References header of a reply.
const MaxThreadRefs = 20

// Outgoing is a reply to send.
type Outgoing struct {
	// MessageID is the Message-ID to send, without angle brackets (MessageIDFor).
	MessageID   string
	FromName    string
	FromAddress string
	To          string
	Cc, Bcc     []string
	Subject     string
	InReplyTo   string
	References  []string
	Text        string
	// HTMLText, when set, is the HTML of Text (spec 0039: a reply written with format); it
	// is sanitized before it goes out. Empty means the HTML is built from Text.
	HTMLText string
	Quote    *Quote
	// Locale of the quote's introduction line ("es" or "en").
	Locale string
	Date   time.Time
	Files  []File
	// ListUnsubscribe is the one-click unsubscribe address of a campaign mail (RFC 8058):
	// it goes in List-Unsubscribe with List-Unsubscribe-Post. UnsubscribePage is the page the
	// line at the mail's foot links to. Both empty for any other mail.
	ListUnsubscribe string
	UnsubscribePage string
}

// Quote is the previous mail quoted under a reply (spec 0035 §15 P7).
type Quote struct {
	Date                  time.Time
	FromName, FromAddress string
	Text                  string
}

// File is an attachment of a reply.
type File struct {
	Filename, MimeType string
	Body               io.Reader
}

// MessageIDFor is the Message-ID of the mail of an omni message. It is the same on every
// try, so a retried send does not look like a second mail, and its prefix lets the reader
// recognise its own mail in INBOX.
func MessageIDFor(messageID, address string) string {
	_, domain, _ := strings.Cut(address, "@")
	if domain == "" {
		domain = "omni.invalid"
	}
	return OwnIDPrefix + messageID + "@" + domain
}

var replyPrefix = regexp.MustCompile(`(?i)^\s*(re|aw|rv|sv)\s*:`)

// ReplySubject is "Re: subject" unless it already says so.
func ReplySubject(subject string) string {
	subject = strings.TrimSpace(subject)
	if subject == "" || replyPrefix.MatchString(subject) {
		return subject
	}
	return "Re: " + subject
}

// ThreadReferences is the References of a reply to a mail with parent's id and references.
func ThreadReferences(parentRefs []string, parentID string) []string {
	refs := append([]string(nil), parentRefs...)
	if parentID != "" {
		refs = append(refs, parentID)
	}
	if len(refs) > MaxThreadRefs {
		refs = append(refs[:1], refs[len(refs)-MaxThreadRefs+1:]...)
	}
	return refs
}

// SenderName is the From name: "Ana de Empresa" (friendly) or "Empresa" (professional),
// as the inbox's sender name style says (spec 0022, spec 0035 §15 P7).
func SenderName(friendly bool, agent, company, locale string) string {
	company = strings.TrimSpace(company)
	agent = strings.TrimSpace(agent)
	if !friendly || agent == "" {
		return company
	}
	if company == "" {
		return agent
	}
	if locale == "en" {
		return agent + " from " + company
	}
	return agent + " de " + company
}

func (o Outgoing) quoteIntro() string {
	q := o.Quote
	who := q.FromAddress
	if q.FromName != "" {
		who = q.FromName + " <" + q.FromAddress + ">"
	}
	if o.Locale == "en" {
		return fmt.Sprintf("On %s, %s wrote:", q.Date.Format("Jan 2, 2006 at 15:04"), who)
	}
	return fmt.Sprintf("El %s, %s escribió:", q.Date.Format("02/01/2006 15:04"), who)
}

// unsubscribeLine is the foot of a campaign mail, in the mail's language.
func (o Outgoing) unsubscribeLine() string {
	if o.Locale == "en" {
		return "Don't want emails like this one? Unsubscribe:"
	}
	return "¿No quieres recibir más correos como este? Date de baja:"
}

func (o Outgoing) plain() string {
	b := strings.TrimSpace(o.Text)
	if o.UnsubscribePage != "" {
		b += "\n\n--\n" + o.unsubscribeLine() + " " + o.UnsubscribePage
	}
	if o.Quote == nil || strings.TrimSpace(o.Quote.Text) == "" {
		return b
	}
	var sb strings.Builder
	sb.WriteString(b)
	sb.WriteString("\n\n")
	sb.WriteString(o.quoteIntro())
	sb.WriteString("\n")
	for _, l := range strings.Split(strings.TrimSpace(o.Quote.Text), "\n") {
		sb.WriteString("> ")
		sb.WriteString(l)
		sb.WriteString("\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

var linkRE = regexp.MustCompile(`https?://[^\s<>"]+`)

func textToHTML(s string) string {
	esc := html.EscapeString(s)
	esc = linkRE.ReplaceAllStringFunc(esc, func(u string) string {
		return `<a href="` + u + `">` + u + `</a>`
	})
	return strings.ReplaceAll(esc, "\n", "<br>\n")
}

func (o Outgoing) html() string {
	var sb strings.Builder
	sb.WriteString(`<div dir="auto">`)
	if o.HTMLText != "" {
		sb.WriteString(Sanitize(o.HTMLText))
	} else {
		sb.WriteString(textToHTML(strings.TrimSpace(o.Text)))
	}
	sb.WriteString(`</div>`)
	if o.UnsubscribePage != "" {
		sb.WriteString(`<br><div style="color:#666;font-size:12px">`)
		sb.WriteString(html.EscapeString(o.unsubscribeLine()))
		sb.WriteString(` <a href="`)
		sb.WriteString(html.EscapeString(o.UnsubscribePage))
		sb.WriteString(`">`)
		sb.WriteString(html.EscapeString(o.UnsubscribePage))
		sb.WriteString(`</a></div>`)
	}
	if o.Quote != nil && strings.TrimSpace(o.Quote.Text) != "" {
		sb.WriteString(`<br><div>`)
		sb.WriteString(html.EscapeString(o.quoteIntro()))
		sb.WriteString(`</div><blockquote type="cite" style="margin:0 0 0 .8ex;border-left:1px solid #ccc;padding-left:1ex">`)
		sb.WriteString(textToHTML(strings.TrimSpace(o.Quote.Text)))
		sb.WriteString(`</blockquote>`)
	}
	return sb.String()
}

func angle(id string) string { return "<" + id + ">" }

// Build turns o into a go-mail message.
func (o Outgoing) Build() (*gomail.Msg, error) {
	m := gomail.NewMsg()
	if err := m.FromFormat(o.FromName, o.FromAddress); err != nil {
		return nil, fmt.Errorf("email: from: %w", err)
	}
	if err := m.To(o.To); err != nil {
		return nil, fmt.Errorf("email: to: %w", err)
	}
	if len(o.Cc) > 0 {
		if err := m.Cc(o.Cc...); err != nil {
			return nil, fmt.Errorf("email: cc: %w", err)
		}
	}
	if len(o.Bcc) > 0 {
		if err := m.Bcc(o.Bcc...); err != nil {
			return nil, fmt.Errorf("email: bcc: %w", err)
		}
	}
	m.Subject(o.Subject)
	m.SetMessageIDWithValue(o.MessageID)
	if o.Date.IsZero() {
		m.SetDate()
	} else {
		m.SetDateWithValue(o.Date)
	}
	if o.InReplyTo != "" {
		m.SetGenHeader(gomail.HeaderInReplyTo, angle(o.InReplyTo))
	}
	if len(o.References) > 0 {
		refs := make([]string, len(o.References))
		for i, r := range o.References {
			refs[i] = angle(r)
		}
		m.SetGenHeader(gomail.HeaderReferences, strings.Join(refs, " "))
	}
	if o.ListUnsubscribe != "" {
		m.SetGenHeader(gomail.HeaderListUnsubscribe, angle(o.ListUnsubscribe))
		m.SetGenHeader(gomail.HeaderListUnsubscribePost, "List-Unsubscribe=One-Click")
	}
	m.SetBodyString(gomail.TypeTextPlain, o.plain())
	m.AddAlternativeString(gomail.TypeTextHTML, o.html())
	for _, f := range o.Files {
		opts := []gomail.FileOption{}
		if f.MimeType != "" {
			opts = append(opts, gomail.WithFileContentType(gomail.ContentType(f.MimeType)))
		}
		if err := m.AttachReader(f.Filename, f.Body, opts...); err != nil {
			return nil, fmt.Errorf("email: attach: %w", err)
		}
	}
	return m, nil
}

// Send sends o through the mailbox's SMTP server. The error is ErrLoginFailed,
// ErrPrivateNetwork, a *SendError or another error (network: retry).
func (n Network) Send(ctx context.Context, s Server, o Outgoing) error {
	m, err := o.Build()
	if err != nil {
		return &SendError{Permanent: true, err: err}
	}
	c, err := n.smtpClient(s)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*n.timeout())
	defer cancel()
	if err := c.DialAndSendWithContext(ctx, m); err != nil {
		return smtpError(err)
	}
	return nil
}
