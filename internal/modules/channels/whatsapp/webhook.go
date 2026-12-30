package whatsapp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/channels"
)

// HeaderSignature is where Meta puts "sha256=" + hex(HMAC-SHA256(app secret, raw body)).
const HeaderSignature = "X-Hub-Signature-256"

const objectWABA = "whatsapp_business_account"

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/channels/whatsapp")

var webhookEvents, _ = meter.Int64Counter("omni.whatsapp.webhook.events",
	metric.WithDescription("WhatsApp webhook items by kind (message|status|ignored|dropped)."))

func count(kind string) {
	webhookEvents.Add(context.Background(), 1, metric.WithAttributes(attribute.String("kind", kind)))
}

// Adapter is the channels adapter of WhatsApp: it checks Meta's signature and turns the
// body into provider-neutral events. It is pure: no network, no database, no logs.
type Adapter struct{}

var (
	_ channels.Adapter    = Adapter{}
	_ channels.Handshaker = Adapter{}
)

// Key implements channels.Adapter.
func (Adapter) Key() string { return Key }

// Receive implements channels.Adapter. The App Secret is mandatory, so an unsigned or
// wrongly signed body is refused before it is parsed (spec 0020 §5.1).
func (Adapter) Receive(credentials map[string]string, header http.Header, body []byte, _ time.Time) ([]channels.InboundEvent, error) {
	if !ValidSignature([]byte(credentials[FieldAppSecret]), header.Get(HeaderSignature), body) {
		return nil, channels.ErrUnauthorized
	}
	return Parse(body)
}

// ValidSignature checks Meta's signature of body in constant time. An empty secret never
// validates.
func ValidSignature(secret []byte, header string, body []byte) bool {
	if len(secret) == 0 {
		return false
	}
	hexSig, ok := strings.CutPrefix(header, "sha256=")
	if !ok {
		return false
	}
	got, err := hex.DecodeString(hexSig)
	if err != nil {
		return false
	}
	h := hmac.New(sha256.New, secret)
	h.Write(body)
	return hmac.Equal(got, h.Sum(nil))
}

// Sign returns the header value Meta would send for body; tests and the local guide use it.
func Sign(secret, body []byte) string {
	h := hmac.New(sha256.New, secret)
	h.Write(body)
	return "sha256=" + hex.EncodeToString(h.Sum(nil))
}

// Handshake implements channels.Handshaker.
func (Adapter) Handshake(urlToken string, q map[string][]string) (string, bool) {
	return Handshake(urlToken, q)
}

// Handshake answers Meta's subscription check (GET with hub.mode, hub.verify_token and
// hub.challenge). The verify token is the token of the webhook URL, which the resolver
// already matched, so a request that reaches here has proven nothing yet: the value in
// the query must equal it too (constant time). It returns the challenge to echo.
func Handshake(urlToken string, q map[string][]string) (string, bool) {
	get := func(k string) string {
		if v := q[k]; len(v) == 1 {
			return v[0]
		}
		return ""
	}
	if get("hub.mode") != "subscribe" || urlToken == "" {
		return "", false
	}
	if subtle.ConstantTimeCompare([]byte(get("hub.verify_token")), []byte(urlToken)) != 1 {
		return "", false
	}
	ch := get("hub.challenge")
	if ch == "" || len(ch) > 128 || strings.ContainsAny(ch, "<>\"'&\r\n") {
		return "", false
	}
	return ch, true
}

// ---- payload ----

type payload struct {
	Object string `json:"object"`
	Entry  []struct {
		Changes []struct {
			Field string `json:"field"`
			Value value  `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

type value struct {
	Metadata struct {
		PhoneNumberID string `json:"phone_number_id"`
	} `json:"metadata"`
	Contacts []struct {
		WaID    string `json:"wa_id"`
		UserID  string `json:"user_id"`
		Profile struct {
			Name string `json:"name"`
		} `json:"profile"`
	} `json:"contacts"`
	Messages []message `json:"messages"`
	Statuses []status  `json:"statuses"`
	Calls    []call    `json:"calls"`
}

// call is one item of the "calls" field (spec 0069): a call starts (connect) or ends
// (terminate). Its states while it rings come as statuses of type "call".
type call struct {
	ID         string `json:"id"`
	From       string `json:"from"`
	FromUserID string `json:"from_user_id"`
	To         string `json:"to"`
	ToUserID   string `json:"to_user_id"`
	Event      string `json:"event"`
	Timestamp  string `json:"timestamp"`
	Direction  string `json:"direction"`
	Session    *struct {
		SDPType string `json:"sdp_type"`
		SDP     string `json:"sdp"`
	} `json:"session"`
	Status    string `json:"status"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Duration  int    `json:"duration"`
	Errors    []struct {
		Code int `json:"code"`
	} `json:"errors"`
}

type media struct {
	ID       string `json:"id"`
	MimeType string `json:"mime_type"`
	Caption  string `json:"caption"`
	Filename string `json:"filename"`
	Voice    bool   `json:"voice"`
}

// file is the media of a message as an inbound file, or nil without an id.
func (m media) file(class string) []channels.InboundMedia {
	if m.ID == "" {
		return nil
	}
	if class == "audio" && m.Voice {
		class = "voice"
	}
	mt, _, _ := strings.Cut(m.MimeType, ";")
	return []channels.InboundMedia{{
		Ref: clip(m.ID, channels.MaxIDLen), Filename: clip(m.Filename, 255),
		MimeType: clip(strings.TrimSpace(mt), channels.MaxCodeLen), Class: class,
	}}
}

type message struct {
	From       string `json:"from"`
	FromUserID string `json:"from_user_id"`
	ID         string `json:"id"`
	Timestamp  string `json:"timestamp"`
	Type       string `json:"type"`
	Text       struct {
		Body string `json:"body"`
	} `json:"text"`
	Image    media `json:"image"`
	Video    media `json:"video"`
	Audio    media `json:"audio"`
	Document media `json:"document"`
	Sticker  media `json:"sticker"`
	Location struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Name      string  `json:"name"`
		Address   string  `json:"address"`
	} `json:"location"`
	Contacts []struct {
		Name struct {
			FormattedName string `json:"formatted_name"`
		} `json:"name"`
	} `json:"contacts"`
	Button struct {
		Text    string `json:"text"`
		Payload string `json:"payload"`
	} `json:"button"`
	// Context: the contact answered the message ID (spec 0055); a forward carries none.
	Context *struct {
		ID string `json:"id"`
	} `json:"context"`
	// Reaction: the contact reacted to MessageID; no Emoji means it removed it (spec 0045).
	Reaction struct {
		MessageID string `json:"message_id"`
		Emoji     string `json:"emoji"`
	} `json:"reaction"`
	Interactive struct {
		Type        string `json:"type"`
		ButtonReply struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"button_reply"`
		ListReply struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"list_reply"`
		// CallPermissionReply is the customer's answer to a request to call them (spec 0069).
		CallPermissionReply struct {
			Response    string          `json:"response"`
			IsPermanent bool            `json:"is_permanent"`
			Expiration  json.RawMessage `json:"expiration_timestamp"`
		} `json:"call_permission_reply"`
	} `json:"interactive"`
}

type status struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	Status          string `json:"status"`
	Timestamp       string `json:"timestamp"`
	RecipientID     string `json:"recipient_id"`
	RecipientUserID string `json:"recipient_user_id"`
	Pricing         *struct {
		Billable *bool  `json:"billable"`
		Category string `json:"category"`
	} `json:"pricing"`
	Errors []struct {
		Code int `json:"code"`
	} `json:"errors"`
}

// MaxText bounds the text of an inbound event (messages.body allows 20000).
const MaxText = 20000

// Parse turns a webhook body into events. It reads every entry and change of the batch;
// changes other than "messages" are counted as ignored. Message types omni does not model
// as conversation content (system notices) are dropped and counted; reactions are their
// own kind (spec 0045); unknown
// types arrive as ContentUnsupported, so the agent sees that something came.
func Parse(body []byte) ([]channels.InboundEvent, error) {
	var p payload
	if err := json.Unmarshal(body, &p); err != nil || p.Object != objectWABA {
		return nil, channels.ErrMalformed
	}
	var out []channels.InboundEvent
	for _, e := range p.Entry {
		for _, c := range e.Changes {
			switch c.Field {
			case "messages":
				out = append(out, parseValue(c.Value)...)
			case "calls":
				out = append(out, parseCalls(c.Value)...)
			default:
				count("ignored")
			}
		}
	}
	return out, nil
}

func parseValue(v value) []channels.InboundEvent {
	account := v.Metadata.PhoneNumberID
	names := map[string]string{}
	bsuids := map[string]string{}
	for _, c := range v.Contacts {
		for _, k := range []string{c.WaID, c.UserID} {
			if k != "" {
				names[k] = c.Profile.Name
			}
		}
		if c.WaID != "" && c.UserID != "" {
			bsuids[c.WaID] = c.UserID
		}
	}
	var out []channels.InboundEvent
	for _, m := range v.Messages {
		ev, ok := messageEvent(m, account, names, bsuids)
		if !ok {
			count("dropped")
			continue
		}
		count("message")
		out = append(out, ev)
	}
	for _, s := range v.Statuses {
		ev, ok := statusEvent(s, account)
		if !ok {
			count("dropped")
			continue
		}
		count("status")
		out = append(out, ev)
	}
	return out
}

// contactRef prefers the business-scoped user id (BSUID), which survives a hidden phone
// number, and falls back to the WhatsApp id. Numbers are never normalised (spec 0020 §5.3).
func contactRef(userID, waID string, bsuids map[string]string) string {
	if userID != "" {
		return userID
	}
	if b := bsuids[waID]; b != "" {
		return b
	}
	return waID
}

func messageEvent(m message, account string, names, bsuids map[string]string) (channels.InboundEvent, bool) {
	at, ok := unix(m.Timestamp)
	if !ok || m.ID == "" {
		return channels.InboundEvent{}, false
	}
	ref := contactRef(m.FromUserID, m.From, bsuids)
	ev := channels.InboundEvent{
		EventID:    m.ID,
		Kind:       channels.KindMessage,
		ContactRef: ref,
		MessageID:  m.ID,
		OccurredAt: at,
		AccountRef: account,
	}
	if IsPhoneID(m.From) {
		ev.ContactPhone = "+" + m.From
	}
	if m.Context != nil {
		ev.ReplyTo = m.Context.ID
	}
	if n := names[ref]; n != "" {
		ev.ContactName = clip(n, 200)
	} else if n := names[m.From]; n != "" {
		ev.ContactName = clip(n, 200)
	}
	switch m.Type {
	case "text":
		ev.ContentType, ev.Text = channels.ContentText, m.Text.Body
	case "image":
		ev.ContentType, ev.Text, ev.Media = channels.ContentImage, m.Image.Caption, m.Image.file("image")
	case "video":
		ev.ContentType, ev.Text, ev.Media = channels.ContentVideo, m.Video.Caption, m.Video.file("video")
	case "audio":
		ev.ContentType, ev.Media = channels.ContentAudio, m.Audio.file("audio")
	case "sticker":
		ev.ContentType, ev.Media = channels.ContentSticker, m.Sticker.file("sticker")
	case "document":
		// The file card shows the name: the text is only the caption (spec 0029).
		ev.ContentType, ev.Text, ev.Media = channels.ContentDocument, m.Document.Caption, m.Document.file("document")
	case "location":
		l := m.Location
		ev.ContentType, ev.Text = channels.ContentLocation, location(m)
		if l.Latitude != 0 || l.Longitude != 0 {
			ev.Location = channels.NewLocation(l.Latitude, l.Longitude, l.Name, l.Address)
		}
	case "contacts":
		var ns []string
		for _, c := range m.Contacts {
			if n := strings.TrimSpace(c.Name.FormattedName); n != "" {
				ns = append(ns, n)
			}
		}
		ev.ContentType, ev.Text = channels.ContentContacts, strings.Join(ns, ", ")
	case "button":
		ev.ContentType, ev.Text = channels.ContentText, m.Button.Text
	case "interactive":
		if m.Interactive.Type == "call_permission_reply" {
			return permissionEvent(ev, m)
		}
		ev.ContentType, ev.Text = channels.ContentText, firstNonEmpty(m.Interactive.ButtonReply.Title, m.Interactive.ListReply.Title)
		// The option the contact picked (spec 0062), as omni gave it.
		ev.OptionRef = channels.OptionRef(firstNonEmpty(m.Interactive.ButtonReply.ID, m.Interactive.ListReply.ID))
		if ev.Text == "" {
			ev.ContentType = channels.ContentUnsupported
		}
	case "reaction":
		// The reaction's own wamid is the event; the message it points at is MessageID.
		if m.Reaction.MessageID == "" {
			return channels.InboundEvent{}, false
		}
		ev.Kind, ev.MessageID, ev.Text = channels.KindReaction, m.Reaction.MessageID, m.Reaction.Emoji
		if ev.Validate() != nil {
			return channels.InboundEvent{}, false
		}
		return ev, true
	case "system", "ephemeral", "request_welcome":
		return channels.InboundEvent{}, false
	default:
		ev.ContentType = channels.ContentUnsupported
	}
	ev.Text = clip(ev.Text, MaxText)
	if ev.ContentType == channels.ContentUnsupported {
		// Meta may resend the same wamid later with the real content (spec 0020 §5.3). With
		// the same event id the receipt would be taken for a repeat and the content lost.
		ev.EventID = m.ID + ":unsupported"
	}
	if ev.Validate() != nil {
		return channels.InboundEvent{}, false
	}
	return ev, true
}

func statusEvent(s status, account string) (channels.InboundEvent, bool) {
	at, ok := unix(s.Timestamp)
	if !ok || s.ID == "" {
		return channels.InboundEvent{}, false
	}
	switch s.Status {
	case channels.StatusSent, channels.StatusDelivered, channels.StatusRead, channels.StatusFailed:
	default:
		return channels.InboundEvent{}, false
	}
	ev := channels.InboundEvent{
		EventID:    s.ID + ":" + s.Status,
		Kind:       channels.KindStatus,
		ContactRef: contactRef(s.RecipientUserID, s.RecipientID, nil),
		MessageID:  s.ID,
		Status:     s.Status,
		OccurredAt: at,
		AccountRef: account,
	}
	if s.Status == channels.StatusFailed && len(s.Errors) > 0 && s.Errors[0].Code > 0 {
		ev.FailureCode = strconv.Itoa(s.Errors[0].Code)
	}
	if s.Pricing != nil {
		ev.PricingCategory = clip(s.Pricing.Category, channels.MaxCodeLen)
		ev.Billable = s.Pricing.Billable
	}
	if ev.Validate() != nil {
		return channels.InboundEvent{}, false
	}
	return ev, true
}

func location(m message) string {
	l := m.Location
	parts := []string{}
	for _, s := range []string{l.Name, l.Address} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, ", ")
	}
	if l.Latitude == 0 && l.Longitude == 0 {
		return ""
	}
	return strconv.FormatFloat(l.Latitude, 'f', 6, 64) + "," + strconv.FormatFloat(l.Longitude, 'f', 6, 64)
}

func unix(s string) (time.Time, bool) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}, false
	}
	return time.Unix(n, 0).UTC(), true
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

// parseCalls reads the "calls" field (spec 0069): connect and terminate of each call, and the
// states of a call the business started.
func parseCalls(v value) []channels.InboundEvent {
	account := v.Metadata.PhoneNumberID
	names := map[string]string{}
	bsuids := map[string]string{}
	for _, c := range v.Contacts {
		for _, k := range []string{c.WaID, c.UserID} {
			if k != "" {
				names[k] = c.Profile.Name
			}
		}
		if c.WaID != "" && c.UserID != "" {
			bsuids[c.WaID] = c.UserID
		}
	}
	var out []channels.InboundEvent
	for _, c := range v.Calls {
		ev, ok := callEvent(c, account, names, bsuids)
		if !ok {
			count("dropped")
			continue
		}
		count("call")
		out = append(out, ev)
	}
	for _, s := range v.Statuses {
		if s.Type != "call" {
			count("dropped")
			continue
		}
		ev, ok := callStatusEvent(s, account)
		if !ok {
			count("dropped")
			continue
		}
		count("call")
		out = append(out, ev)
	}
	return out
}

func callEvent(c call, account string, names, bsuids map[string]string) (channels.InboundEvent, bool) {
	at, ok := unix(c.Timestamp)
	if !ok || c.ID == "" {
		return channels.InboundEvent{}, false
	}
	in := &channels.InboundCall{CallID: c.ID, Event: c.Event}
	// The customer is the caller of a call they start and the callee of one the business starts.
	waID, userID := c.From, c.FromUserID
	switch c.Direction {
	case "USER_INITIATED":
		in.Direction = channels.CallInbound
	case "BUSINESS_INITIATED":
		in.Direction = channels.CallOutbound
		waID, userID = c.To, c.ToUserID
	default:
		return channels.InboundEvent{}, false
	}
	ref := contactRef(userID, waID, bsuids)
	ev := channels.InboundEvent{
		EventID: c.ID + ":" + c.Event, Kind: channels.KindCall, ContactRef: ref, OccurredAt: at, AccountRef: account, Call: in,
	}
	if IsPhoneID(waID) {
		ev.ContactPhone = "+" + waID
	}
	if n := names[ref]; n != "" {
		ev.ContactName = clip(n, 200)
	} else if n := names[waID]; n != "" {
		ev.ContactName = clip(n, 200)
	}
	switch c.Event {
	case channels.CallConnect:
		// The offer of a call the customer starts, the answer to omni's offer otherwise.
		want := "offer"
		if in.Direction == channels.CallOutbound {
			want = "answer"
		}
		if c.Session == nil || c.Session.SDPType != want {
			return channels.InboundEvent{}, false
		}
		in.SDP = c.Session.SDP
	case channels.CallTerminate:
		in.Status = clip(c.Status, channels.MaxCodeLen)
		if c.Duration > 0 {
			in.Duration = c.Duration
		}
		if t, ok := unix(c.StartTime); ok {
			in.StartedAt = &t
		}
		if t, ok := unix(c.EndTime); ok {
			in.EndedAt = &t
		}
		if len(c.Errors) > 0 && c.Errors[0].Code > 0 {
			in.ErrorCode = strconv.Itoa(c.Errors[0].Code)
		}
	default:
		return channels.InboundEvent{}, false
	}
	if ev.Validate() != nil {
		return channels.InboundEvent{}, false
	}
	return ev, true
}

// permissionEvent is the customer's answer to omni's request to call them: a call event of
// its own, keyed by the answer's message id.
func permissionEvent(ev channels.InboundEvent, m message) (channels.InboundEvent, bool) {
	r := m.Interactive.CallPermissionReply
	in := &channels.InboundCall{CallID: m.ID, Event: channels.CallPermission, Direction: channels.CallOutbound,
		Status: r.Response, Permanent: r.IsPermanent && r.Response == "accept"}
	if secs, ok := unixValue(r.Expiration); ok && r.Response == "accept" && !in.Permanent {
		in.ExpiresAt = &secs
	}
	ev.Kind, ev.MessageID, ev.Call = channels.KindCall, "", in
	if ev.Validate() != nil {
		return channels.InboundEvent{}, false
	}
	return ev, true
}

// unixValue reads Unix seconds Meta sends as a number or as a string.
func unixValue(raw json.RawMessage) (time.Time, bool) {
	if len(raw) == 0 {
		return time.Time{}, false
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		var n json.Number
		if json.Unmarshal(raw, &n) != nil {
			return time.Time{}, false
		}
		s = n.String()
	}
	return unix(s)
}

// callStatusEvent is a state of a call the business started: RINGING, ACCEPTED or REJECTED.
func callStatusEvent(s status, account string) (channels.InboundEvent, bool) {
	at, ok := unix(s.Timestamp)
	if !ok || s.ID == "" {
		return channels.InboundEvent{}, false
	}
	switch s.Status {
	case "RINGING", "ACCEPTED", "REJECTED":
	default:
		return channels.InboundEvent{}, false
	}
	ev := channels.InboundEvent{
		EventID: s.ID + ":" + strings.ToLower(s.Status), Kind: channels.KindCall,
		ContactRef: contactRef(s.RecipientUserID, s.RecipientID, nil), OccurredAt: at, AccountRef: account,
		Call: &channels.InboundCall{CallID: s.ID, Event: channels.CallStatus, Direction: channels.CallOutbound, Status: s.Status},
	}
	if IsPhoneID(s.RecipientID) {
		ev.ContactPhone = "+" + s.RecipientID
	}
	if ev.Validate() != nil {
		return channels.InboundEvent{}, false
	}
	return ev, true
}
