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

	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// MaxTextLen is Meta's limit for the body of a text message, in characters.
const MaxTextLen = 4096

// Errors of a send that never reached Meta.
var (
	ErrBadRecipient = errors.New("whatsapp: invalid recipient")
	ErrBadText      = errors.New("whatsapp: text must have 1 to 4096 characters")
	ErrBadTemplate  = errors.New("whatsapp: invalid template")
	ErrBadReaction  = errors.New("whatsapp: invalid reaction")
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
	// ReplyTo is the wamid of the message a text or a file answers (spec 0055); the contact
	// sees it quoted. Empty sends no context.
	ReplyTo string
}

// quote adds the context of ReplyTo to a message.
func (s Sender) quote(msg map[string]any) {
	if s.ReplyTo != "" && len(s.ReplyTo) <= 255 {
		msg["context"] = map[string]any{"message_id": s.ReplyTo}
	}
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
	s.quote(msg)
	return s.post(ctx, msg)
}

// SendReaction puts the business's emoji on a message of the chat (spec 0045); an empty
// emoji removes it. It returns the wamid of the reaction: Meta reports a reaction it could
// not deliver (a message older than 30 days, deleted or unknown) as a failed status of it.
func (s Sender) SendReaction(ctx context.Context, to, messageID, emoji string) (string, error) {
	if messageID == "" || len(messageID) > 255 || len(emoji) > 32 {
		return "", ErrBadReaction
	}
	msg, err := s.base(to)
	if err != nil {
		return "", err
	}
	msg["type"] = "reaction"
	msg["reaction"] = map[string]any{"message_id": messageID, "emoji": emoji}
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
	cursorRe     = regexp.MustCompile(`^[A-Za-z0-9_=\-]{1,512}$`)
)

// Template is an approved template as the composer shows it.
type Template = integrations.Template

// TemplatePage is one page of the catalogue; Next is empty on the last page.
type TemplatePage = integrations.TemplatePage

type templateData struct {
	Name            string `json:"name"`
	Language        string `json:"language"`
	Status          string `json:"status"`
	Category        string `json:"category"`
	ParameterFormat string `json:"parameter_format"`
	Components      []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"components"`
}

type templatesResponse struct {
	Data   []templateData `json:"data"`
	Paging struct {
		Cursors struct {
			After string `json:"after"`
		} `json:"cursors"`
		Next string `json:"next"`
	} `json:"paging"`
}

// TemplatePageSize is how many templates a page asks Meta for.
const TemplatePageSize = 50

const templateFields = "name,language,status,category,parameter_format,components"

// Templates reads one page of the approved templates of the business account. Templates
// whose body Meta does not give, or that use variables outside the body, are left out:
// omni only fills body variables in this spec.
func (c *Client) Templates(ctx context.Context, businessAccountID, token, cursor string) (TemplatePage, error) {
	if !numericID.MatchString(businessAccountID) || (cursor != "" && !cursorRe.MatchString(cursor)) {
		return TemplatePage{}, ErrBadTemplate
	}
	q := url.Values{
		"fields": {templateFields},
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
		if t, ok := usableTemplate(d); ok {
			out.Templates = append(out.Templates, t)
		}
	}
	if r.Paging.Next != "" && cursorRe.MatchString(r.Paging.Cursors.After) {
		out.Next = r.Paging.Cursors.After
	}
	return out, nil
}

// TemplateByName finds the approved template with exactly that name and language. It
// returns integrations.ErrTemplateNotFound when there is none omni can send.
func (c *Client) TemplateByName(ctx context.Context, businessAccountID, token, name, language string) (Template, error) {
	if !numericID.MatchString(businessAccountID) || !templateName.MatchString(name) || !languageCode.MatchString(language) {
		return Template{}, ErrBadTemplate
	}
	q := url.Values{
		"fields":   {templateFields},
		"status":   {"APPROVED"},
		"name":     {name},
		"language": {language},
		"limit":    {strconv.Itoa(TemplatePageSize)},
	}
	var r templatesResponse
	if err := c.call(ctx, http.MethodGet, businessAccountID+"/message_templates", token, q, nil, &r); err != nil {
		return Template{}, err
	}
	// Meta's name filter also matches parts of names: only the exact one counts.
	for _, d := range r.Data {
		if d.Name != name || d.Language != language {
			continue
		}
		if t, ok := usableTemplate(d); ok {
			return t, nil
		}
	}
	return Template{}, integrations.ErrTemplateNotFound
}

// usableTemplate turns what Meta lists into a Template, or reports false for one omni
// cannot send: not approved, a name or language out of shape, no body, or variables
// outside the body.
func usableTemplate(d templateData) (Template, bool) {
	if d.Status != "APPROVED" || !templateName.MatchString(d.Name) || !languageCode.MatchString(d.Language) {
		return Template{}, false
	}
	t := Template{Name: d.Name, Language: d.Language, Category: clip(strings.ToLower(d.Category), 64),
		Named: strings.EqualFold(d.ParameterFormat, "NAMED")}
	for _, comp := range d.Components {
		switch strings.ToUpper(comp.Type) {
		case "BODY":
			t.Body = comp.Text
		case "HEADER", "BUTTONS":
			if strings.Contains(comp.Text, "{{") {
				return Template{}, false
			}
		}
	}
	if strings.TrimSpace(t.Body) == "" || len(t.Body) > MaxText {
		return Template{}, false
	}
	t.Variables = integrations.BodyVariables(t.Body, t.Named)
	if len(t.Variables) > integrations.MaxTemplateVariables {
		return Template{}, false
	}
	return t, true
}

// Choice is one option of an interactive message (spec 0062): ID comes back in the
// contact's answer.
type Choice struct {
	ID, Title, Description string
}

// Limits of interactive messages (Meta's reply buttons and lists).
const (
	MaxButtons          = 3
	MaxListRows         = 10
	MaxButtonTitle      = 20
	MaxRowTitle         = 24
	MaxRowDescription   = 72
	MaxChoiceID         = 200
	MaxInteractiveBody  = 1024
	MaxListButtonLength = 20
)

// ErrBadChoices means the options do not fit an interactive message.
var ErrBadChoices = errors.New("whatsapp: options do not fit an interactive message")

// SendOptions sends text with options: reply buttons, or a list opened by button when list
// is set. It returns Meta's message id.
func (s Sender) SendOptions(ctx context.Context, to, text string, choices []Choice, list bool, button string) (string, error) {
	if n := utf8.RuneCountInString(text); n == 0 || n > MaxInteractiveBody || strings.TrimSpace(text) == "" {
		return "", ErrBadText
	}
	if err := checkChoices(choices, list, button); err != nil {
		return "", err
	}
	msg, err := s.base(to)
	if err != nil {
		return "", err
	}
	in := map[string]any{"body": map[string]any{"text": text}}
	if list {
		rows := make([]map[string]any, len(choices))
		for i, c := range choices {
			rows[i] = map[string]any{"id": c.ID, "title": c.Title}
			if c.Description != "" {
				rows[i]["description"] = c.Description
			}
		}
		in["type"] = "list"
		in["action"] = map[string]any{"button": button, "sections": []map[string]any{{"rows": rows}}}
	} else {
		buttons := make([]map[string]any, len(choices))
		for i, c := range choices {
			buttons[i] = map[string]any{"type": "reply", "reply": map[string]any{"id": c.ID, "title": c.Title}}
		}
		in["type"] = "button"
		in["action"] = map[string]any{"buttons": buttons}
	}
	msg["type"] = "interactive"
	msg["interactive"] = in
	s.quote(msg)
	return s.post(ctx, msg)
}

func checkChoices(choices []Choice, list bool, button string) error {
	limit, title := MaxButtons, MaxButtonTitle
	if list {
		limit, title = MaxListRows, MaxRowTitle
		if n := utf8.RuneCountInString(button); n == 0 || n > MaxListButtonLength {
			return ErrBadChoices
		}
	}
	if len(choices) == 0 || len(choices) > limit {
		return ErrBadChoices
	}
	for _, c := range choices {
		n := utf8.RuneCountInString(c.Title)
		if n == 0 || n > title || c.ID == "" || len(c.ID) > MaxChoiceID ||
			utf8.RuneCountInString(c.Description) > MaxRowDescription || (!list && c.Description != "") {
			return ErrBadChoices
		}
	}
	return nil
}
