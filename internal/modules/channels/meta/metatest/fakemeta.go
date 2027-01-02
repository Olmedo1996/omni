// Package metatest is a fake of Meta's Messenger and Instagram APIs for tests and local
// trials (spec 0051 §11): the endpoints omni calls (page or account, subscribed_apps,
// messages, profiles, Instagram token refresh, files) and the webhooks Meta sends, signed
// with the App Secret. One server stands for both graph.facebook.com and
// graph.instagram.com. It keeps everything in memory and is safe for concurrent use.
package metatest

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
	"strings"
	"sync"
	"time"
)

// Account is a Facebook page or an Instagram account at the fake.
type Account struct {
	ID string
	// Instagram: an Instagram account (graph.instagram.com) instead of a page.
	Instagram bool
	Name      string
	Username  string
	Token     string
}

// Person is a contact the fake knows the profile of.
type Person struct {
	ID        string
	FirstName string
	LastName  string
	Username  string
}

// Sent is one message the fake accepted on POST /{id}/messages.
type Sent struct {
	ID        string
	AccountID string
	To        string
	Text      string
	// Attachment of a file sent by multipart upload: its type and size.
	Attachment string
	Filename   string
	Size       int
	// URL of a file sent by link (Instagram, spec 0074), and the type the fake downloaded.
	URL         string
	ContentType string
	// MessagingType and Tag as Messenger received them.
	MessagingType string
	Tag           string
	// Metadata omni sent with the message (spec 0051 §5.4).
	Metadata string
	// QuickReplies of a message with options (spec 0062), as sent.
	QuickReplies []QuickReply
}

// QuickReply is a quick reply of a message the account sent.
type QuickReply struct {
	Title   string `json:"title"`
	Payload string `json:"payload"`
}

// Reaction is a reaction the account sent on Instagram: Love false removes it.
type Reaction struct {
	To, MID string
	Love    bool
}

// CommentAction is what omni did on a comment (spec 0061): a public reply, a private
// reply or hiding it.
type CommentAction struct {
	// Kind is "reply", "private" or "hide".
	Kind    string
	Comment string
	Text    string
	Hidden  bool
	// ID is the id the fake gave the reply (a comment id or a message id).
	ID string
}

// Meta is the fake. Create it with New and serve it with httptest.NewServer(m).
type Meta struct {
	// Fetch downloads a file sent by link; nil is a plain GET. Set it before the first send.
	Fetch     func(ctx context.Context, link string) (size int, contentType string, err error)
	mu        sync.Mutex
	accounts  map[string]Account // by id
	byToken   map[string]string  // token → account id
	refused   map[string]bool    // tokens answered with 190
	people    map[string]Person
	sent      []Sent
	reactions []Reaction
	comments  []CommentAction
	// privates are the comments that already had their private reply (Meta allows one).
	privates   map[string]bool
	commenters map[string]string // comment id → its author's id in direct messages
	subscribed map[string][]string
	files      map[string][]byte
	next       int
	// FailNext makes the next send answer this Meta error code (0: none).
	failNext int
}

// New returns a fake with the given accounts.
func New(accounts ...Account) *Meta {
	m := &Meta{accounts: map[string]Account{}, byToken: map[string]string{}, refused: map[string]bool{},
		people: map[string]Person{}, privates: map[string]bool{}, commenters: map[string]string{}, subscribed: map[string][]string{}, files: map[string][]byte{}}
	for _, a := range accounts {
		m.accounts[a.ID] = a
		m.byToken[a.Token] = a.ID
	}
	return m
}

// AddPerson makes the fake answer the profile of p.
func (m *Meta) AddPerson(p Person) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.people[p.ID] = p
}

// AddFile serves body at /files/{name}; the URL to put in a webhook is base+"/files/"+name.
func (m *Meta) AddFile(name string, body []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[name] = body
}

// RefuseToken makes the fake answer 190 to a token.
func (m *Meta) RefuseToken(token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refused[token] = true
}

// FailNextSend makes the next send fail with Meta's code.
func (m *Meta) FailNextSend(code int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failNext = code
}

// Sent returns a copy of the messages the fake accepted.
func (m *Meta) Sent() []Sent {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Sent(nil), m.sent...)
}

// Reactions returns the reactions omni sent, in order.
func (m *Meta) Reactions() []Reaction {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Reaction(nil), m.reactions...)
}

// CommentActions returns what omni did on comments, in order.
func (m *Meta) CommentActions() []CommentAction {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]CommentAction(nil), m.comments...)
}

// Subscribed returns the webhook fields an account was subscribed to.
func (m *Meta) Subscribed(id string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.subscribed[id]...)
}

func writeError(w http.ResponseWriter, status, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": code, "message": "fake error"}})
}

func writeErrorSub(w http.ResponseWriter, status, code, subcode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": code, "error_subcode": subcode, "message": "fake error"}})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// ServeHTTP implements http.Handler.
func (m *Meta) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if name, ok := strings.CutPrefix(r.URL.Path, "/files/"); ok {
		m.mu.Lock()
		body, found := m.files[name]
		m.mu.Unlock()
		if !found {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(body))
		_, _ = w.Write(body)
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	m.mu.Lock()
	id, known := m.byToken[token]
	refused := m.refused[token]
	m.mu.Unlock()
	if !known || refused {
		writeError(w, http.StatusUnauthorized, 190)
		return
	}
	if r.URL.Path == "/refresh_access_token" {
		m.refresh(w, token, id)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}
	parts = parts[1:] // drop the version
	acc := m.account(id)
	target := parts[0]
	if target == "me" {
		target = acc.ID
	}
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet && target == acc.ID:
		if acc.Instagram {
			writeJSON(w, map[string]any{"user_id": acc.ID, "username": acc.Username, "name": acc.Name})
		} else {
			writeJSON(w, map[string]any{"id": acc.ID, "name": acc.Name})
		}
	case len(parts) == 1 && r.Method == http.MethodGet:
		m.profile(w, acc, target)
	case len(parts) == 2 && parts[1] == "subscribed_apps" && r.Method == http.MethodPost && target == acc.ID:
		m.mu.Lock()
		m.subscribed[acc.ID] = strings.Split(r.URL.Query().Get("subscribed_fields"), ",")
		m.mu.Unlock()
		writeJSON(w, map[string]any{"success": true})
	case len(parts) == 2 && parts[1] == "messages" && r.Method == http.MethodPost && target == acc.ID:
		m.send(w, r, acc)
	case len(parts) == 2 && (parts[1] == "comments" || parts[1] == "replies") && r.Method == http.MethodPost:
		m.replyComment(w, r, target)
	case len(parts) == 1 && r.Method == http.MethodPost:
		m.hideComment(w, r, target)
	default:
		writeError(w, http.StatusBadRequest, 100)
	}
}

func (m *Meta) account(id string) Account {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.accounts[id]
}

func (m *Meta) profile(w http.ResponseWriter, acc Account, id string) {
	m.mu.Lock()
	p, ok := m.people[id]
	m.mu.Unlock()
	if !ok {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	if acc.Instagram {
		writeJSON(w, map[string]any{"name": strings.TrimSpace(p.FirstName + " " + p.LastName), "username": p.Username})
		return
	}
	writeJSON(w, map[string]any{"first_name": p.FirstName, "last_name": p.LastName})
}

func (m *Meta) refresh(w http.ResponseWriter, token, id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	fresh := fmt.Sprintf("%s-refreshed-%d", token, m.next)
	delete(m.byToken, token)
	m.byToken[fresh] = id
	a := m.accounts[id]
	a.Token = fresh
	m.accounts[id] = a
	writeJSON(w, map[string]any{"access_token": fresh, "token_type": "bearer", "expires_in": 60 * 24 * 3600})
}

func (m *Meta) replyComment(w http.ResponseWriter, r *http.Request, comment string) {
	var in struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Message == "" {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if code := m.failNext; code != 0 {
		m.failNext = 0
		writeError(w, http.StatusBadRequest, code)
		return
	}
	m.next++
	id := fmt.Sprintf("%d%06d", 900000, m.next)
	m.comments = append(m.comments, CommentAction{Kind: "reply", Comment: comment, Text: in.Message, ID: id})
	writeJSON(w, map[string]any{"id": id})
}

func (m *Meta) hideComment(w http.ResponseWriter, r *http.Request, comment string) {
	hidden := r.URL.Query().Get("hide") == "true"
	if r.URL.Query().Get("hide") == "" {
		var in struct {
			IsHidden bool `json:"is_hidden"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, 100)
			return
		}
		hidden = in.IsHidden
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.comments = append(m.comments, CommentAction{Kind: "hide", Comment: comment, Hidden: hidden})
	writeJSON(w, map[string]any{"success": true})
}

// privateReply answers a private reply to a comment: one per comment, from the person who
// wrote it (PrivateTo maps a comment to that person's id in direct messages).
func (m *Meta) privateReply(w http.ResponseWriter, acc Account, comment, text, metadata string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.privates[comment] {
		writeError(w, http.StatusBadRequest, 10900) // already replied privately
		return
	}
	m.privates[comment] = true
	m.next++
	id := fmt.Sprintf("m_fake_%d", m.next)
	to := m.commenters[comment]
	m.comments = append(m.comments, CommentAction{Kind: "private", Comment: comment, Text: text, ID: id})
	m.sent = append(m.sent, Sent{ID: id, AccountID: acc.ID, To: to, Text: text, Metadata: metadata})
	writeJSON(w, map[string]any{"recipient_id": to, "message_id": id})
}

func (m *Meta) send(w http.ResponseWriter, r *http.Request, acc Account) {
	s := Sent{AccountID: acc.ID}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		if err := r.ParseMultipartForm(32 << 20); err != nil { //nolint:gosec // bounded by MaxBytesReader above
			writeError(w, http.StatusBadRequest, 100)
			return
		}
		var rec struct {
			ID string `json:"id"`
		}
		var msg struct {
			Attachment struct {
				Type string `json:"type"`
			} `json:"attachment"`
			Metadata string `json:"metadata"`
		}
		_ = json.Unmarshal([]byte(r.FormValue("recipient")), &rec)
		_ = json.Unmarshal([]byte(r.FormValue("message")), &msg)
		f, h, err := r.FormFile("filedata")
		if err != nil {
			writeError(w, http.StatusBadRequest, 100)
			return
		}
		body, _ := io.ReadAll(f)
		s.To, s.Attachment, s.Filename, s.Size, s.Metadata = rec.ID, msg.Attachment.Type, h.Filename, len(body), msg.Metadata
		s.MessagingType, s.Tag = r.FormValue("messaging_type"), r.FormValue("tag")
	} else {
		var in struct {
			Recipient struct {
				ID        string `json:"id"`
				CommentID string `json:"comment_id"`
			} `json:"recipient"`
			MessagingType string `json:"messaging_type"`
			Tag           string `json:"tag"`
			SenderAction  string `json:"sender_action"`
			Payload       struct {
				MessageID string `json:"message_id"`
				Reaction  string `json:"reaction"`
			} `json:"payload"`
			Message struct {
				Text         string       `json:"text"`
				Metadata     string       `json:"metadata"`
				QuickReplies []QuickReply `json:"quick_replies"`
				Attachment   *struct {
					Type    string `json:"type"`
					Payload struct {
						URL string `json:"url"`
					} `json:"payload"`
				} `json:"attachment"`
			} `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || (in.Recipient.ID == "" && in.Recipient.CommentID == "") {
			writeError(w, http.StatusBadRequest, 100)
			return
		}
		if in.Recipient.CommentID != "" {
			m.privateReply(w, acc, in.Recipient.CommentID, in.Message.Text, in.Message.Metadata)
			return
		}
		if in.SenderAction == "react" || in.SenderAction == "unreact" {
			m.mu.Lock()
			m.reactions = append(m.reactions, Reaction{To: in.Recipient.ID, MID: in.Payload.MessageID, Love: in.Payload.Reaction == "love"})
			m.mu.Unlock()
			writeJSON(w, map[string]any{"recipient_id": in.Recipient.ID})
			return
		}
		s.To, s.Text, s.MessagingType, s.Tag, s.Metadata = in.Recipient.ID, in.Message.Text, in.MessagingType, in.Tag, in.Message.Metadata
		s.QuickReplies = in.Message.QuickReplies
		if a := in.Message.Attachment; a != nil {
			// Like Meta, download the file while the request runs; a link that does not work is
			// error 100 with subcode 2018047.
			get := m.Fetch
			if get == nil {
				get = Fetch
			}
			size, ct, err := get(r.Context(), a.Payload.URL)
			if err != nil {
				writeErrorSub(w, http.StatusBadRequest, 100, 2018047)
				return
			}
			s.Attachment, s.URL, s.Size, s.ContentType = a.Type, a.Payload.URL, size, ct
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if code := m.failNext; code != 0 {
		m.failNext = 0
		status := http.StatusBadRequest
		if code == 190 {
			status = http.StatusUnauthorized
		}
		writeError(w, status, code)
		return
	}
	m.next++
	s.ID = fmt.Sprintf("m_fake_%d", m.next)
	m.sent = append(m.sent, s)
	writeJSON(w, map[string]any{"recipient_id": s.To, "message_id": s.ID})
}

// Fetch downloads a file sent by link, as Meta does, and returns its size and type.
func Fetch(ctx context.Context, link string) (int, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return 0, "", err
	}
	res, err := http.DefaultClient.Do(req) //nolint:gosec // a test fake that fetches what omni gives it
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return 0, "", fmt.Errorf("fetch: %d", res.StatusCode)
	}
	n, err := io.Copy(io.Discard, io.LimitReader(res.Body, 64<<20))
	return int(n), res.Header.Get("Content-Type"), err
}

// Message is what a contact writes, for a webhook body.
type Message struct {
	From string
	MID  string
	Text string
	// FileURL makes it an attachment of FileType (image, audio, video, file).
	FileURL  string
	FileType string
	At       time.Time
	// QuickReply is the payload of the quick reply the person tapped (spec 0062).
	QuickReply string
}

// Inbound returns the webhook body Meta sends for messages to the account.
func Inbound(acc Account, msgs ...Message) []byte {
	object := "page"
	if acc.Instagram {
		object = "instagram"
	}
	items := make([]map[string]any, 0, len(msgs))
	for _, msg := range msgs {
		at := msg.At
		if at.IsZero() {
			at = time.Now()
		}
		body := map[string]any{"mid": msg.MID}
		if msg.Text != "" {
			body["text"] = msg.Text
		}
		if msg.FileURL != "" {
			body["attachments"] = []map[string]any{{"type": msg.FileType, "payload": map[string]any{"url": msg.FileURL}}}
		}
		if msg.QuickReply != "" {
			body["quick_reply"] = map[string]any{"payload": msg.QuickReply}
		}
		items = append(items, map[string]any{
			"sender": map[string]any{"id": msg.From}, "recipient": map[string]any{"id": acc.ID},
			"timestamp": at.UnixMilli(), "message": body,
		})
	}
	b, _ := json.Marshal(map[string]any{"object": object, "entry": []map[string]any{{"id": acc.ID, "time": time.Now().UnixMilli(), "messaging": items}}})
	return b
}

// Echo returns the webhook body Meta sends for a message the account sent to to: from omni
// (metadata "omni:<id>") or from Meta's own app (no metadata).
func Echo(acc Account, to, mid, text, metadata string, at time.Time) []byte {
	object := "page"
	if acc.Instagram {
		object = "instagram"
	}
	if at.IsZero() {
		at = time.Now()
	}
	msg := map[string]any{"mid": mid, "text": text, "is_echo": true}
	if metadata != "" {
		msg["metadata"] = metadata
	}
	b, _ := json.Marshal(map[string]any{"object": object, "entry": []map[string]any{{"id": acc.ID, "messaging": []map[string]any{{
		"sender": map[string]any{"id": acc.ID}, "recipient": map[string]any{"id": to}, "timestamp": at.UnixMilli(), "message": msg,
	}}}}})
	return b
}

// Deleted returns the webhook body Meta sends when a contact deletes a message.
func Deleted(acc Account, from, mid string) []byte {
	object := "page"
	if acc.Instagram {
		object = "instagram"
	}
	b, _ := json.Marshal(map[string]any{"object": object, "entry": []map[string]any{{"id": acc.ID, "messaging": []map[string]any{{
		"sender": map[string]any{"id": from}, "recipient": map[string]any{"id": acc.ID}, "timestamp": time.Now().UnixMilli(),
		"message": map[string]any{"mid": mid, "is_deleted": true},
	}}}}})
	return b
}

// ReadUpTo returns the webhook body of Messenger's read report: everything sent to the
// contact up to the watermark was read (spec 0081).
func ReadUpTo(page Account, from string, watermark time.Time) []byte {
	b, _ := json.Marshal(map[string]any{"object": "page", "entry": []map[string]any{{"id": page.ID, "messaging": []map[string]any{{
		"sender": map[string]any{"id": from}, "recipient": map[string]any{"id": page.ID}, "timestamp": time.Now().UnixMilli(),
		"read": map[string]any{"watermark": watermark.UnixMilli()},
	}}}}})
	return b
}

// Delivered returns the webhook body of Messenger's delivery report for the mids.
func Delivered(acc Account, to string, mids ...string) []byte {
	b, _ := json.Marshal(map[string]any{"object": "page", "entry": []map[string]any{{"id": acc.ID, "messaging": []map[string]any{{
		"sender": map[string]any{"id": to}, "recipient": map[string]any{"id": acc.ID}, "timestamp": time.Now().UnixMilli(),
		"delivery": map[string]any{"mids": mids, "watermark": time.Now().UnixMilli()},
	}}}}})
	return b
}

// Comment is a public comment of a person on a post, for a webhook body (spec 0061).
type Comment struct {
	ID       string
	PostID   string
	From     string
	Name     string
	Text     string
	ParentID string
	// DMID is the person's id in direct messages (what a private reply answers); empty is From.
	DMID string
	At   time.Time
}

// CommentInbound returns the webhook body Meta sends for a new comment, and remembers who
// wrote it for its private reply.
func (m *Meta) CommentInbound(acc Account, c Comment) []byte {
	m.mu.Lock()
	to := c.DMID
	if to == "" {
		to = c.From
	}
	m.commenters[c.ID] = to
	m.mu.Unlock()
	return CommentBody(acc, c, "add")
}

// CommentBody returns a comment webhook body with the verb (add, edited, remove; Instagram
// sends only additions).
func CommentBody(acc Account, c Comment, verb string) []byte {
	at := c.At
	if at.IsZero() {
		at = time.Now()
	}
	var entry map[string]any
	if acc.Instagram {
		value := map[string]any{"id": c.ID, "text": c.Text, "from": map[string]any{"id": c.From, "username": c.Name},
			"media": map[string]any{"id": c.PostID, "media_product_type": "FEED"}}
		if c.ParentID != "" {
			value["parent_id"] = c.ParentID
		}
		entry = map[string]any{"id": acc.ID, "time": at.Unix(), "changes": []map[string]any{{"field": "comments", "value": value}}}
	} else {
		parent := c.ParentID
		if parent == "" {
			parent = c.PostID
		}
		value := map[string]any{"item": "comment", "verb": verb, "comment_id": c.ID, "post_id": c.PostID, "parent_id": parent,
			"message": c.Text, "created_time": at.Unix(), "from": map[string]any{"id": c.From, "name": c.Name},
			"post": map[string]any{"permalink_url": "https://www.facebook.com/" + c.PostID}}
		entry = map[string]any{"id": acc.ID, "time": at.Unix(), "changes": []map[string]any{{"field": "feed", "value": value}}}
	}
	object := "page"
	if acc.Instagram {
		object = "instagram"
	}
	b, _ := json.Marshal(map[string]any{"object": object, "entry": []map[string]any{entry}})
	return b
}

// Sign returns the X-Hub-Signature-256 header Meta sends for body.
func Sign(secret string, body []byte) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(body)
	return "sha256=" + hex.EncodeToString(h.Sum(nil))
}

// Post sends a signed webhook body to omni's URL.
func Post(ctx context.Context, url, secret string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", Sign(secret, body))
	return http.DefaultClient.Do(req)
}
