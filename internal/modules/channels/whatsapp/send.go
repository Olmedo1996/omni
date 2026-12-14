package whatsapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxTextLen is Meta's limit for the body of a text message, in characters.
const MaxTextLen = 4096

// Errors of a send that never reached Meta.
var (
	ErrBadRecipient = errors.New("whatsapp: invalid recipient")
	ErrBadText      = errors.New("whatsapp: text must have 1 to 4096 characters")
	ErrBadTemplate  = errors.New("whatsapp: invalid template")
)

// waID is a WhatsApp id: the digits of a phone number. Anything else Meta gives as a
// contact id is a business-scoped user id (BSUID), which goes in "recipient": Meta accepts
// a BSUID in "to" and drops the message without an error (spec 0020 §5.4).
var waID = regexp.MustCompile(`^[0-9]{5,20}$`)

// IsPhoneID reports whether ref is a WhatsApp phone id rather than a BSUID.
func IsPhoneID(ref string) bool { return waID.MatchString(ref) }

// Sender sends from one connected number.
type Sender struct {
	Graph         *Client
	PhoneNumberID string
	AccessToken   string
}

type sendResponse struct {
	Messages []struct {
		ID string `json:"id"`
	} `json:"messages"`
}

func (s Sender) base(ref string) (map[string]any, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" || len(ref) > 255 || strings.ContainsAny(ref, " \t\r\n/") {
		return nil, ErrBadRecipient
	}
	m := map[string]any{"messaging_product": "whatsapp", "recipient_type": "individual"}
	if IsPhoneID(ref) {
		m["to"] = ref
	} else {
		m["recipient"] = ref
	}
	return m, nil
}

func (s Sender) post(ctx context.Context, msg map[string]any) (_ string, err error) {
	if !numericID.MatchString(s.PhoneNumberID) {
		return "", ErrBadRecipient
	}
	defer func(start time.Time) { observeSend(ctx, start, err) }(time.Now())
	var out sendResponse
	if err := s.Graph.call(ctx, http.MethodPost, s.PhoneNumberID+"/messages", s.AccessToken, nil, msg, &out); err != nil {
		return "", err
	}
	if len(out.Messages) == 0 || out.Messages[0].ID == "" || len(out.Messages[0].ID) > 255 {
		// Meta answered 2xx without an id: it may have taken the message.
		return "", &Error{Class: ClassUnknown, Status: http.StatusOK}
	}
	return out.Messages[0].ID, nil
}

// SendText sends a free text message to the contact and returns Meta's message id
// (wamid). Errors are *Error (see Class) or one of the errors above.
func (s Sender) SendText(ctx context.Context, to, text string) (string, error) {
	if n := utf8.RuneCountInString(text); n == 0 || n > MaxTextLen || strings.TrimSpace(text) == "" {
		return "", ErrBadText
	}
	msg, err := s.base(to)
	if err != nil {
		return "", err
	}
	msg["type"] = "text"
	msg["text"] = map[string]any{"body": text, "preview_url": false}
	return s.post(ctx, msg)
}

// TemplateSend is a template to send with the values of its body variables, keyed by
// position ("1", "2"…) or by name, as the template declares.
type TemplateSend struct {
	Name      string
	Language  string
	Named     bool
	Variables map[string]string
}

// SendTemplate sends an approved template and returns Meta's message id.
func (s Sender) SendTemplate(ctx context.Context, to string, t TemplateSend) (string, error) {
	if !templateName.MatchString(t.Name) || !languageCode.MatchString(t.Language) {
		return "", ErrBadTemplate
	}
	msg, err := s.base(to)
	if err != nil {
		return "", err
	}
	tpl := map[string]any{"name": t.Name, "language": map[string]any{"code": t.Language}}
	if len(t.Variables) > 0 {
		keys := make([]string, 0, len(t.Variables))
		for k := range t.Variables {
			keys = append(keys, k)
		}
		if t.Named {
			sort.Strings(keys)
		} else {
			sort.Slice(keys, func(i, j int) bool { a, _ := strconv.Atoi(keys[i]); b, _ := strconv.Atoi(keys[j]); return a < b })
		}
		params := make([]map[string]any, 0, len(keys))
		for _, k := range keys {
			p := map[string]any{"type": "text", "text": t.Variables[k]}
			if t.Named {
				p["parameter_name"] = k
			}
			params = append(params, p)
		}
		tpl["components"] = []map[string]any{{"type": "body", "parameters": params}}
	}
	msg["type"] = "template"
	msg["template"] = tpl
	return s.post(ctx, msg)
}

// ---- templates ----

var (
	templateName = regexp.MustCompile(`^[a-z0-9_]{1,512}$`)
	languageCode = regexp.MustCompile(`^[A-Za-z]{2,3}(_[A-Za-z0-9]{2,8})?$`)
	positional   = regexp.MustCompile(`\{\{\s*([0-9]{1,2})\s*\}\}`)
	namedVar     = regexp.MustCompile(`\{\{\s*([a-z][a-z0-9_]{0,63})\s*\}\}`)
)

// Template is an approved template as the composer shows it.
type Template struct {
	Name      string
	Language  string
	Category  string
	Body      string
	Named     bool
	Variables []string // "1", "2"… or the names, in order of first use
}

// Render fills the body with values; it reports whether every variable has a non-empty
// value and no value is for a variable the body does not have.
func (t Template) Render(values map[string]string) (string, bool) {
	want := map[string]bool{}
	for _, v := range t.Variables {
		want[v] = true
	}
	if len(values) != len(want) {
		return "", false
	}
	for k, v := range values {
		if !want[k] || strings.TrimSpace(v) == "" || utf8.RuneCountInString(v) > 1024 {
			return "", false
		}
	}
	re := positional
	if t.Named {
		re = namedVar
	}
	out := re.ReplaceAllStringFunc(t.Body, func(m string) string {
		return values[re.FindStringSubmatch(m)[1]]
	})
	return out, true
}

// TemplatePage is one page of the catalogue; Next is empty on the last page.
type TemplatePage struct {
	Templates []Template
	Next      string
}

type templatesResponse struct {
	Data []struct {
		Name            string `json:"name"`
		Language        string `json:"language"`
		Status          string `json:"status"`
		Category        string `json:"category"`
		ParameterFormat string `json:"parameter_format"`
		Components      []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"components"`
	} `json:"data"`
	Paging struct {
		Cursors struct {
			After string `json:"after"`
		} `json:"cursors"`
		Next string `json:"next"`
	} `json:"paging"`
}

// TemplatePageSize is how many templates a page asks Meta for.
const TemplatePageSize = 50

var cursorRe = regexp.MustCompile(`^[A-Za-z0-9_=\-]{1,512}$`)

// Templates reads one page of the approved templates of the business account. Templates
// whose body Meta does not give, or that use variables outside the body, are left out:
// omni only fills body variables in this spec.
func (c *Client) Templates(ctx context.Context, businessAccountID, token, cursor string) (TemplatePage, error) {
	if !numericID.MatchString(businessAccountID) || (cursor != "" && !cursorRe.MatchString(cursor)) {
		return TemplatePage{}, ErrBadTemplate
	}
	q := url.Values{
		"fields": {"name,language,status,category,parameter_format,components"},
		"status": {"APPROVED"},
		"limit":  {strconv.Itoa(TemplatePageSize)},
	}
	if cursor != "" {
		q.Set("after", cursor)
	}
	var r templatesResponse
	if err := c.call(ctx, http.MethodGet, businessAccountID+"/message_templates", token, q, nil, &r); err != nil {
		return TemplatePage{}, err
	}
	var out TemplatePage
	for _, d := range r.Data {
		if d.Status != "APPROVED" || !templateName.MatchString(d.Name) || !languageCode.MatchString(d.Language) {
			continue
		}
		t := Template{Name: d.Name, Language: d.Language, Category: clip(strings.ToLower(d.Category), 64),
			Named: strings.EqualFold(d.ParameterFormat, "NAMED")}
		ok := true
		for _, comp := range d.Components {
			switch strings.ToUpper(comp.Type) {
			case "BODY":
				t.Body = comp.Text
			case "HEADER", "BUTTONS":
				if strings.Contains(comp.Text, "{{") {
					ok = false
				}
			}
		}
		if !ok || strings.TrimSpace(t.Body) == "" || len(t.Body) > MaxText {
			continue
		}
		t.Variables = variables(t.Body, t.Named)
		out.Templates = append(out.Templates, t)
	}
	if r.Paging.Next != "" && cursorRe.MatchString(r.Paging.Cursors.After) {
		out.Next = r.Paging.Cursors.After
	}
	return out, nil
}

func variables(body string, named bool) []string {
	re := positional
	if named {
		re = namedVar
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	if !named {
		sort.Slice(out, func(i, j int) bool { a, _ := strconv.Atoi(out[i]); b, _ := strconv.Atoi(out[j]); return a < b })
	}
	return out
}
