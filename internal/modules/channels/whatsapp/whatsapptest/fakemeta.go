// Package whatsapptest is a fake of Meta's WhatsApp Cloud API for tests and local trials
// (spec 0020 §11): the Graph endpoints omni calls (number, numbers of the business account,
// templates, messages, media) and the webhooks Meta sends, signed with the App Secret. It keeps
// everything in memory and is safe for concurrent use. Never use it against real data.
package whatsapptest

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Number is a phone number registered at the fake, in a business account (WABA).
type Number struct {
	PhoneNumberID      string
	BusinessAccountID  string
	DisplayPhoneNumber string
	VerifiedName       string
}

// Template is an approved template the fake lists. Body uses {{1}} or {{name}}.
type Template struct {
	Name     string
	Language string
	Category string
	Named    bool
	Body     string
}

// Sent is one message the fake accepted on POST /{phone}/messages.
type Sent struct {
	ID            string
	PhoneNumberID string
	Token         string
	// To is the phone id ("to") or the BSUID ("recipient").
	To        string
	ByBSUID   bool
	Type      string // text, template, reaction or a media type
	Text      string
	Template  string
	Language  string
	Variables map[string]string
	// MediaID, Caption and Filename of a media message (image, audio, video, document).
	MediaID  string
	Caption  string
	Filename string
	// ReactTo and Emoji of a reaction (spec 0045); Emoji "" removes it.
	ReactTo string
	Emoji   string
	// ReplyTo is the wamid of the context: the message it answers (spec 0055).
	ReplyTo string
	// Interactive is "button" or "list" for a message with options (spec 0062); Text is its
	// body, Choices its options and ListButton the button that opens a list.
	Interactive string
	Choices     []Choice
	ListButton  string
}

// Choice is one option of an interactive message (spec 0062).
type Choice struct {
	ID          string
	Title       string
	Description string
}

// Media is a file the fake holds: one a test put there for a contact to send, or one omni
// uploaded.
type Media struct {
	ID       string
	MimeType string
	Filename string
	Body     []byte
}

// Meta is the fake. Create it with New, serve it with httptest.NewServer(m) and point
// WHATSAPP_GRAPH_BASE_URL at it.
type Meta struct {
	mu        sync.Mutex
	numbers   map[string]Number
	tokens    map[string]bool // accepted access tokens
	templates []Template
	sent      []Sent
	next      int
	hook      func(token, wamid string)
	health    map[string]NumberHealth // by phone number id
	expiry    map[string]time.Time    // access token expiry, by token (absent: never)
	media     map[string]Media
	uploads   []Media
	calls     callState // spec 0069
}

// NumberHealth is what the fake says of a number's state and quality (spec 0023).
type NumberHealth struct {
	// Status is Meta's status of the number (CONNECTED when empty).
	Status string
	// Quality is Meta's quality rating (GREEN when empty).
	Quality string
}

// New returns a fake that accepts the given tokens for the given numbers.
func New(tokens []string, numbers ...Number) *Meta {
	m := &Meta{numbers: map[string]Number{}, tokens: map[string]bool{}, health: map[string]NumberHealth{},
		expiry: map[string]time.Time{}, media: map[string]Media{}}
	for _, t := range tokens {
		m.tokens[t] = true
	}
	for _, n := range numbers {
		m.numbers[n.PhoneNumberID] = n
	}
	return m
}

// AddNumber makes the fake know one more phone number.
func (m *Meta) AddNumber(n Number) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.numbers[n.PhoneNumberID] = n
}

// AcceptToken makes the fake accept (true) or refuse with code 190 (false) a token.
func (m *Meta) AcceptToken(token string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens[token] = ok
}

// SetHealth sets what the fake reports of a number's status and quality.
func (m *Meta) SetHealth(phone string, h NumberHealth) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.health[phone] = h
}

// SetTokenExpiry makes debug_token report that a token expires at t (zero: never).
func (m *Meta) SetTokenExpiry(token string, t time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t.IsZero() {
		delete(m.expiry, token)
		return
	}
	m.expiry[token] = t
}

// SetTemplates replaces the approved templates.
func (m *Meta) SetTemplates(ts ...Template) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.templates = append([]Template(nil), ts...)
}

// BeforeSendAnswer sets a function that runs on every send, accepted or refused, before
// the fake answers and outside its lock: a test can block there or change things
// meanwhile. nil removes it.
func (m *Meta) BeforeSendAnswer(f func(token, wamid string)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hook = f
}

// Sent returns a copy of the messages accepted so far, in order.
func (m *Meta) Sent() []Sent {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Sent(nil), m.sent...)
}

// SendAttempts is how many sends were refused for the token plus how many were accepted.
func (m *Meta) SendAttempts() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.next
}

// AddMedia stores a file under its id, as one a contact sent: GET /{version}/{id} gives
// its URL and the URL gives its bytes, both with an accepted token.
func (m *Meta) AddMedia(md Media) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.media[md.ID] = md
}

// Uploads returns a copy of the files omni uploaded, in order.
func (m *Meta) Uploads() []Media {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Media(nil), m.uploads...)
}

// ServeHTTP implements http.Handler: /{version}/{object}[/{edge}], and /files/{id} for the
// bytes of a media file.
func (m *Meta) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 2 && parts[0] == "files" && r.Method == http.MethodGet {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		m.file(w, parts[1], token)
		return
	}
	if len(parts) < 2 || !strings.HasPrefix(parts[0], "v") {
		writeError(w, http.StatusNotFound, 100)
		return
	}
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	object, edge := parts[1], ""
	if len(parts) > 2 {
		edge = parts[2]
	}
	switch {
	case r.Method == http.MethodPost && edge == "messages":
		m.send(w, r, object, token)
	case r.Method == http.MethodPost && edge == "calls":
		m.callAction(w, r, object, token)
	case r.Method == http.MethodGet && edge == "call_permissions":
		m.callPermissions(w, r, token)
	case r.Method == http.MethodPost && edge == "settings":
		m.setSettings(w, r, object, token)
	case r.Method == http.MethodPost && edge == "media":
		m.upload(w, r, object, token)
	case r.Method == http.MethodGet && edge == "" && m.hasMedia(object):
		m.mediaInfo(w, r, object, token)
	case r.Method == http.MethodGet && object == "debug_token" && edge == "":
		m.debugToken(w, r, token)
	case r.Method == http.MethodGet && edge == "":
		m.number(w, object, token)
	case r.Method == http.MethodGet && edge == "phone_numbers":
		m.phoneNumbers(w, object, token)
	case r.Method == http.MethodGet && edge == "message_templates":
		m.listTemplates(w, r, object, token)
	default:
		writeError(w, http.StatusBadRequest, 100)
	}
}

func (m *Meta) hasMedia(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.media[id]
	return ok
}

func (m *Meta) mediaInfo(w http.ResponseWriter, r *http.Request, id, token string) {
	if !m.tokenOK(token) {
		writeError(w, http.StatusUnauthorized, 190)
		return
	}
	m.mu.Lock()
	md := m.media[id]
	m.mu.Unlock()
	writeJSON(w, map[string]any{"messaging_product": "whatsapp", "id": md.ID, "mime_type": md.MimeType,
		"file_size": len(md.Body), "url": "http://" + r.Host + "/files/" + md.ID})
}

func (m *Meta) file(w http.ResponseWriter, id, token string) {
	if !m.tokenOK(token) {
		writeError(w, http.StatusUnauthorized, 190)
		return
	}
	m.mu.Lock()
	md, ok := m.media[id]
	m.mu.Unlock()
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", md.MimeType)
	w.Header().Set("Content-Length", strconv.Itoa(len(md.Body)))
	_, _ = w.Write(md.Body)
}

func (m *Meta) upload(w http.ResponseWriter, r *http.Request, phone, token string) {
	if !m.tokenOK(token) {
		writeError(w, http.StatusUnauthorized, 190)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil || r.FormValue("messaging_product") != "whatsapp" { //nolint:gosec // bounded by MaxBytesReader above
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	f, h, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	defer func() { _ = f.Close() }()
	body, err := io.ReadAll(f)
	if err != nil {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	m.mu.Lock()
	_, known := m.numbers[phone]
	m.next++
	md := Media{ID: strconv.Itoa(900000 + m.next), MimeType: r.FormValue("type"), Filename: h.Filename, Body: body}
	if known {
		m.media[md.ID] = md
		m.uploads = append(m.uploads, md)
	}
	m.mu.Unlock()
	if !known {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	writeJSON(w, map[string]any{"id": md.ID})
}

func (m *Meta) tokenOK(token string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return token != "" && m.tokens[token]
}

func (m *Meta) number(w http.ResponseWriter, phone, token string) {
	if !m.tokenOK(token) {
		writeError(w, http.StatusUnauthorized, 190)
		return
	}
	m.mu.Lock()
	n, ok := m.numbers[phone]
	m.mu.Unlock()
	if !ok {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	m.mu.Lock()
	h := m.health[phone]
	m.mu.Unlock()
	if h.Status == "" {
		h.Status = "CONNECTED"
	}
	if h.Quality == "" {
		h.Quality = "GREEN"
	}
	writeJSON(w, map[string]any{"id": n.PhoneNumberID, "display_phone_number": n.DisplayPhoneNumber,
		"verified_name": n.VerifiedName, "quality_rating": h.Quality, "status": h.Status,
		"name_status": "APPROVED", "messaging_limit_tier": "TIER_1K"})
}

// debugToken answers GET /debug_token?input_token=... for the token itself.
func (m *Meta) debugToken(w http.ResponseWriter, r *http.Request, token string) {
	input := r.URL.Query().Get("input_token")
	if !m.tokenOK(token) || input != token {
		writeError(w, http.StatusBadRequest, 190)
		return
	}
	m.mu.Lock()
	exp, ok := m.expiry[token]
	m.mu.Unlock()
	var at int64
	if ok {
		at = exp.Unix()
	}
	writeJSON(w, map[string]any{"data": map[string]any{"is_valid": true, "expires_at": at}})
}

func (m *Meta) phoneNumbers(w http.ResponseWriter, waba, token string) {
	if !m.tokenOK(token) {
		writeError(w, http.StatusUnauthorized, 190)
		return
	}
	m.mu.Lock()
	data := []map[string]any{}
	for _, n := range m.numbers {
		if n.BusinessAccountID == waba {
			data = append(data, map[string]any{"id": n.PhoneNumberID})
		}
	}
	m.mu.Unlock()
	writeJSON(w, map[string]any{"data": data})
}

func (m *Meta) listTemplates(w http.ResponseWriter, r *http.Request, waba, token string) {
	if !m.tokenOK(token) {
		writeError(w, http.StatusUnauthorized, 190)
		return
	}
	q := r.URL.Query()
	name, lang := q.Get("name"), q.Get("language")
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 {
		limit = 25
	}
	m.mu.Lock()
	known := false
	for _, n := range m.numbers {
		known = known || n.BusinessAccountID == waba
	}
	var data []map[string]any
	for _, t := range m.templates {
		// Meta's name filter matches parts of names too.
		if (name != "" && !strings.Contains(t.Name, name)) || (lang != "" && t.Language != lang) {
			continue
		}
		format := "POSITIONAL"
		if t.Named {
			format = "NAMED"
		}
		data = append(data, map[string]any{"name": t.Name, "language": t.Language, "status": "APPROVED",
			"category": t.Category, "parameter_format": format,
			"components": []map[string]any{{"type": "BODY", "text": t.Body}}})
	}
	m.mu.Unlock()
	if !known {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	if len(data) > limit {
		data = data[:limit]
	}
	writeJSON(w, map[string]any{"data": data})
}

type mediaBody struct {
	ID       string `json:"id"`
	Caption  string `json:"caption"`
	Filename string `json:"filename"`
}

type sendBody struct {
	To        string `json:"to"`
	Recipient string `json:"recipient"`
	Type      string `json:"type"`
	Text      struct {
		Body string `json:"body"`
	} `json:"text"`
	Image    *mediaBody `json:"image"`
	Audio    *mediaBody `json:"audio"`
	Video    *mediaBody `json:"video"`
	Document *mediaBody `json:"document"`
	Reaction struct {
		MessageID string `json:"message_id"`
		Emoji     string `json:"emoji"`
	} `json:"reaction"`
	Context struct {
		MessageID string `json:"message_id"`
	} `json:"context"`
	Interactive *struct {
		Type string `json:"type"`
		Body struct {
			Text string `json:"text"`
		} `json:"body"`
		Action struct {
			Button  string `json:"button"`
			Buttons []struct {
				Reply struct {
					ID    string `json:"id"`
					Title string `json:"title"`
				} `json:"reply"`
			} `json:"buttons"`
			Sections []struct {
				Rows []struct {
					ID          string `json:"id"`
					Title       string `json:"title"`
					Description string `json:"description"`
				} `json:"rows"`
			} `json:"sections"`
		} `json:"action"`
	} `json:"interactive"`
	Template struct {
		Name     string `json:"name"`
		Language struct {
			Code string `json:"code"`
		} `json:"language"`
		Components []struct {
			Parameters []struct {
				Text string `json:"text"`
				Name string `json:"parameter_name"`
			} `json:"parameters"`
		} `json:"components"`
	} `json:"template"`
}

func (m *Meta) send(w http.ResponseWriter, r *http.Request, phone, token string) {
	var b sendBody
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	m.mu.Lock()
	m.next++
	wamid := "wamid.FAKE" + strconv.Itoa(m.next)
	ok := token != "" && m.tokens[token]
	_, known := m.numbers[phone]
	hook := m.hook
	m.mu.Unlock()
	if hook != nil {
		hook(token, wamid)
	}
	switch {
	case !ok:
		writeError(w, http.StatusUnauthorized, 190)
		return
	case !known:
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	s := Sent{ID: wamid, PhoneNumberID: phone, Token: token, To: b.To, Type: b.Type, Text: b.Text.Body,
		Template: b.Template.Name, Language: b.Template.Language.Code, ReactTo: b.Reaction.MessageID, Emoji: b.Reaction.Emoji,
		ReplyTo: b.Context.MessageID}
	if b.Recipient != "" {
		s.To, s.ByBSUID = b.Recipient, true
	}
	if in := b.Interactive; in != nil {
		s.Interactive, s.Text, s.ListButton = in.Type, in.Body.Text, in.Action.Button
		for _, bt := range in.Action.Buttons {
			s.Choices = append(s.Choices, Choice{ID: bt.Reply.ID, Title: bt.Reply.Title})
		}
		for _, sec := range in.Action.Sections {
			for _, r := range sec.Rows {
				s.Choices = append(s.Choices, Choice{ID: r.ID, Title: r.Title, Description: r.Description})
			}
		}
	}
	for _, md := range []*mediaBody{b.Image, b.Audio, b.Video, b.Document} {
		if md != nil {
			s.MediaID, s.Caption, s.Filename = md.ID, md.Caption, md.Filename
		}
	}
	for _, c := range b.Template.Components {
		for i, p := range c.Parameters {
			if s.Variables == nil {
				s.Variables = map[string]string{}
			}
			key := p.Name
			if key == "" {
				key = strconv.Itoa(i + 1)
			}
			s.Variables[key] = p.Text
		}
	}
	m.mu.Lock()
	m.sent = append(m.sent, s)
	m.mu.Unlock()
	writeJSON(w, map[string]any{"messaging_product": "whatsapp",
		"contacts": []map[string]any{{"input": s.To, "wa_id": s.To}}, "messages": []map[string]any{{"id": wamid}}})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
		"message": "fake meta error", "type": "OAuthException", "code": code, "fbtrace_id": "fake"}})
}

// ---- webhooks ----

// Inbound is a message from a contact, as Meta delivers it.
type Inbound struct {
	WAMID   string
	From    string // wa_id (phone digits)
	UserID  string // BSUID, optional
	Name    string
	Text    string // a text message; empty with Type set sends that type
	Type    string // "text" by default; "unsupported", "image"…
	At      time.Time
	Caption string
	// MediaID, MimeType and Filename of a media message (image, audio, video, document,
	// sticker); MediaID defaults to "media-" + WAMID.
	MediaID  string
	MimeType string
	Filename string
	// Latitude, Longitude, Place and Address of a location message.
	Latitude, Longitude float64
	Place, Address      string
	// ReactTo is the message a reaction (Type "reaction") points at; Text is its emoji,
	// and an empty Text removes it, as Meta sends no emoji then.
	ReactTo string
	// ReplyTo is the wamid the message answers (its context, spec 0055).
	ReplyTo string
	// Choice is the id of the option tapped (Type "interactive", spec 0062), Text its title;
	// FromList sends it as a list_reply, otherwise as a button_reply.
	Choice   string
	FromList bool
}

// Status is a delivery state of a message omni sent.
type Status struct {
	WAMID       string
	State       string // sent, delivered, read, failed
	To          string
	At          time.Time
	FailureCode int
}

// Webhook builds Meta's webhook body for one phone number: the messages and statuses go in
// one change of one entry.
func Webhook(n Number, msgs []Inbound, statuses []Status) []byte {
	value := map[string]any{
		"messaging_product": "whatsapp",
		"metadata":          map[string]any{"display_phone_number": n.DisplayPhoneNumber, "phone_number_id": n.PhoneNumberID},
	}
	var contacts, messages, sts []map[string]any
	for _, in := range msgs {
		c := map[string]any{"profile": map[string]any{"name": in.Name}, "wa_id": in.From}
		if in.UserID != "" {
			c["user_id"] = in.UserID
		}
		contacts = append(contacts, c)
		typ := in.Type
		if typ == "" {
			typ = "text"
		}
		msg := map[string]any{"from": in.From, "id": in.WAMID, "timestamp": unix(in.At), "type": typ}
		if in.UserID != "" {
			msg["from_user_id"] = in.UserID
		}
		switch typ {
		case "text":
			msg["text"] = map[string]any{"body": in.Text}
		case "image", "audio", "video", "document", "sticker":
			id, mt := in.MediaID, in.MimeType
			if id == "" {
				id = "media-" + in.WAMID
			}
			if mt == "" && typ == "image" {
				mt = "image/jpeg"
			}
			md := map[string]any{"id": id, "mime_type": mt}
			if in.Caption != "" {
				md["caption"] = in.Caption
			}
			if in.Filename != "" {
				md["filename"] = in.Filename
			}
			msg[typ] = md
		case "location":
			loc := map[string]any{"latitude": in.Latitude, "longitude": in.Longitude}
			if in.Place != "" {
				loc["name"] = in.Place
			}
			if in.Address != "" {
				loc["address"] = in.Address
			}
			msg["location"] = loc
		case "unsupported":
			msg["errors"] = []map[string]any{{"code": 131051, "title": "Message type unknown"}}
		case "interactive":
			kind := map[bool]string{true: "list_reply", false: "button_reply"}[in.FromList]
			msg["interactive"] = map[string]any{"type": kind, kind: map[string]any{"id": in.Choice, "title": in.Text}}
		case "reaction":
			re := map[string]any{"message_id": in.ReactTo}
			if in.Text != "" {
				re["emoji"] = in.Text
			}
			msg["reaction"] = re
		}
		if in.ReplyTo != "" {
			msg["context"] = map[string]any{"id": in.ReplyTo}
		}
		messages = append(messages, msg)
	}
	for _, s := range statuses {
		st := map[string]any{"id": s.WAMID, "status": s.State, "timestamp": unix(s.At), "recipient_id": s.To}
		if s.FailureCode != 0 {
			st["errors"] = []map[string]any{{"code": s.FailureCode, "title": "failed"}}
		}
		sts = append(sts, st)
	}
	if contacts != nil {
		value["contacts"] = contacts
		value["messages"] = messages
	}
	if sts != nil {
		value["statuses"] = sts
	}
	b, _ := json.Marshal(map[string]any{
		"object": "whatsapp_business_account",
		"entry": []map[string]any{{"id": n.BusinessAccountID,
			"changes": []map[string]any{{"field": "messages", "value": value}}}},
	})
	return b
}

func unix(t time.Time) string {
	if t.IsZero() {
		t = time.Now()
	}
	return strconv.FormatInt(t.Unix(), 10)
}

// Sign returns the X-Hub-Signature-256 value Meta sends for body.
func Sign(appSecret string, body []byte) string {
	h := hmac.New(sha256.New, []byte(appSecret))
	h.Write(body)
	return "sha256=" + hex.EncodeToString(h.Sum(nil))
}

// Post sends a signed webhook body to url, as Meta does, and returns the status.
func Post(ctx context.Context, client *http.Client, url, appSecret string, body []byte) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", Sign(appSecret, body))
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("whatsapptest: post webhook: %w", err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}
