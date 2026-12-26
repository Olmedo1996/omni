package meta

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/channels"
)

// HeaderSignature is where Meta puts "sha256=" + hex(HMAC-SHA256(app secret, raw body)).
const HeaderSignature = "X-Hub-Signature-256"

// MaxText bounds the text of an inbound event (messages.body allows 20000).
const MaxText = 20000

// Adapter is the channels adapter of Messenger or Instagram: it checks Meta's signature
// and turns the body into provider-neutral events. It is pure: no network, no database,
// no logs.
type Adapter struct {
	// Channel is Messenger or Instagram.
	Channel string
}

var (
	_ channels.Adapter    = Adapter{}
	_ channels.Handshaker = Adapter{}
)

// Key implements channels.Adapter.
func (a Adapter) Key() string { return a.Channel }

// Receive implements channels.Adapter. The App Secret is mandatory, so an unsigned or
// wrongly signed body is refused before it is parsed (spec 0051 §5.1).
func (a Adapter) Receive(credentials map[string]string, header http.Header, body []byte, _ time.Time) ([]channels.InboundEvent, error) {
	if !ValidSignature([]byte(credentials[FieldAppSecret]), header.Get(HeaderSignature), body) {
		return nil, channels.ErrUnauthorized
	}
	return Parse(a.Channel, body)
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

// Sign returns the header value Meta would send for body; tests and the fake use it.
func Sign(secret, body []byte) string {
	h := hmac.New(sha256.New, secret)
	h.Write(body)
	return "sha256=" + hex.EncodeToString(h.Sum(nil))
}

// Handshake implements channels.Handshaker: Meta's subscription check. The verify token is
// the token of the webhook URL, compared in constant time; it returns the challenge.
func (Adapter) Handshake(urlToken string, q map[string][]string) (string, bool) {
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
		ID        string      `json:"id"`
		Messaging []messaging `json:"messaging"`
	} `json:"entry"`
}

type party struct {
	ID string `json:"id"`
}

type attachment struct {
	Type    string `json:"type"`
	Payload struct {
		URL       string `json:"url"`
		Title     string `json:"title"`
		StickerID int64  `json:"sticker_id"`
	} `json:"payload"`
}

type messaging struct {
	Sender    party `json:"sender"`
	Recipient party `json:"recipient"`
	Timestamp int64 `json:"timestamp"`
	Message   *struct {
		MID           string       `json:"mid"`
		Text          string       `json:"text"`
		IsEcho        bool         `json:"is_echo"`
		IsDeleted     bool         `json:"is_deleted"`
		IsUnsupported bool         `json:"is_unsupported"`
		Attachments   []attachment `json:"attachments"`
		// Metadata is what the sender attached; omni sends "omni:<message id>" (§5.4).
		Metadata   string `json:"metadata"`
		QuickReply *struct {
			Payload string `json:"payload"`
		} `json:"quick_reply"`
		ReplyTo *struct {
			// MID is the message the contact answered (spec 0055).
			MID   string `json:"mid"`
			Story *struct {
				URL string `json:"url"`
			} `json:"story"`
		} `json:"reply_to"`
	} `json:"message"`
	Delivery *struct {
		MIDs []string `json:"mids"`
	} `json:"delivery"`
	Read *struct {
		MID string `json:"mid"`
	} `json:"read"`
	Reaction *struct {
		MID    string `json:"mid"`
		Action string `json:"action"`
		Emoji  string `json:"emoji"`
	} `json:"reaction"`
	Postback *struct {
		MID   string `json:"mid"`
		Title string `json:"title"`
	} `json:"postback"`
}

// objects are the webhook object of each channel.
var objects = map[string]string{Messenger: "page", Instagram: "instagram"}

// Parse turns a webhook body of the channel into events. It reads every entry and every
// messaging item of the batch. What omni does not model is dropped and counted.
func Parse(channel string, body []byte) ([]channels.InboundEvent, error) {
	var p payload
	if err := json.Unmarshal(body, &p); err != nil || p.Object == "" || p.Object != objects[channel] {
		return nil, channels.ErrMalformed
	}
	var out []channels.InboundEvent
	for _, e := range p.Entry {
		for _, m := range e.Messaging {
			evs, kind := parseItem(e.ID, m)
			count(channel, kind)
			out = append(out, evs...)
		}
	}
	return out, nil
}

func parseItem(account string, m messaging) ([]channels.InboundEvent, string) {
	if m.Timestamp <= 0 || m.Sender.ID == "" {
		return nil, "dropped"
	}
	at := time.UnixMilli(m.Timestamp).UTC()
	ev := channels.InboundEvent{ContactRef: m.Sender.ID, OccurredAt: at, AccountRef: account}
	switch {
	case m.Message != nil && m.Message.IsEcho:
		// Sent by the page or account: the contact is the recipient (spec 0051 §5.4).
		if m.Message.MID == "" || m.Recipient.ID == "" || m.Message.IsDeleted {
			return nil, "dropped"
		}
		ev = content(ev, m)
		ev.Kind, ev.EventID, ev.MessageID, ev.ContactRef = channels.KindEcho, m.Message.MID+":echo", m.Message.MID, m.Recipient.ID
		ev.EchoOf = clip(m.Message.Metadata, channels.MaxIDLen)
		return valid(ev, "echo")
	case m.Message != nil:
		return message(ev, m)
	case m.Delivery != nil:
		var out []channels.InboundEvent
		for _, mid := range m.Delivery.MIDs {
			d := ev
			d.Kind, d.Status, d.EventID, d.MessageID = channels.KindStatus, channels.StatusDelivered, mid+":delivered", mid
			if d.Validate() == nil {
				out = append(out, d)
			}
		}
		return out, "delivery"
	case m.Read != nil:
		if m.Read.MID == "" {
			// Messenger reports reads up to a time, not per message: not modelled yet.
			return nil, "ignored"
		}
		ev.Kind, ev.Status, ev.EventID, ev.MessageID = channels.KindStatus, channels.StatusRead, m.Read.MID+":read", m.Read.MID
		return valid(ev, "read")
	case m.Reaction != nil:
		if m.Reaction.MID == "" {
			return nil, "dropped"
		}
		emoji := m.Reaction.Emoji
		if m.Reaction.Action == "unreact" {
			emoji = ""
		}
		ev.Kind, ev.MessageID, ev.Text = channels.KindReaction, m.Reaction.MID, emoji
		ev.EventID = clip(m.Reaction.MID+":reaction:"+strconv.FormatInt(m.Timestamp, 10), channels.MaxIDLen)
		return valid(ev, "reaction")
	case m.Postback != nil:
		mid := m.Postback.MID
		if mid == "" {
			mid = "postback:" + m.Sender.ID + ":" + strconv.FormatInt(m.Timestamp, 10)
		}
		ev.Kind, ev.EventID, ev.MessageID = channels.KindMessage, mid, mid
		ev.ContentType, ev.Text = channels.ContentText, clip(m.Postback.Title, MaxText)
		if strings.TrimSpace(ev.Text) == "" {
			return nil, "dropped"
		}
		return valid(ev, "postback")
	}
	return nil, "ignored"
}

func message(ev channels.InboundEvent, m messaging) ([]channels.InboundEvent, string) {
	msg := m.Message
	if msg.MID == "" {
		return nil, "dropped"
	}
	if msg.IsDeleted {
		// The contact took it back: the stored message loses its text (§5.3).
		ev.Kind, ev.EventID, ev.MessageID, ev.ContentType = channels.KindMessage, msg.MID+":deleted", msg.MID, channels.ContentDeleted
		return valid(ev, "deleted")
	}
	if msg.IsUnsupported {
		// Meta may send the same mid later with the content: keep the receipt apart.
		ev.Kind, ev.MessageID, ev.ContentType, ev.Text = channels.KindMessage, msg.MID, channels.ContentUnsupported, msg.Text
		ev.EventID = msg.MID + ":unsupported"
		return valid(ev, "message")
	}
	ev = content(ev, m)
	ev.Kind, ev.MessageID = channels.KindMessage, msg.MID
	if msg.ReplyTo != nil && msg.ReplyTo.MID != "" {
		ev.ReplyTo = msg.ReplyTo.MID
	}
	if ev.EventID == "" {
		ev.EventID = msg.MID
	}
	return valid(ev, "message")
}

// content is what a message holds: its text, files, shared posts and stories.
func content(ev channels.InboundEvent, m messaging) channels.InboundEvent {
	msg := m.Message
	ev.ContentType, ev.Text = channels.ContentText, msg.Text
	var links []string
	shared := false
	for _, a := range msg.Attachments {
		switch a.Type {
		case "image", "audio", "video", "file", "story_mention":
			class, kind := mediaClass(a)
			if a.Payload.URL == "" || len(a.Payload.URL) > channels.MaxMediaRefLen || len(ev.Media) >= channels.MaxMedia {
				continue
			}
			if len(ev.Media) == 0 && ev.ContentType == channels.ContentText {
				ev.ContentType = kind
			}
			ev.Media = append(ev.Media, channels.InboundMedia{Ref: a.Payload.URL, Class: class})
		case "share", "ig_reel", "reel", "ig_post", "fallback", "template":
			if u := strings.TrimSpace(a.Payload.URL); u != "" {
				links = append(links, u)
			} else if t := strings.TrimSpace(a.Payload.Title); t != "" {
				links = append(links, t)
			}
			shared = shared || a.Type != "fallback" && a.Type != "template"
		case "like_heart":
			if ev.Text == "" {
				ev.Text = "\u2764\ufe0f"
			}
		}
	}
	if len(links) > 0 {
		if ev.Text != "" {
			links = append([]string{ev.Text}, links...)
		}
		ev.Text = strings.Join(links, "\n")
		if shared && len(ev.Media) == 0 {
			ev.ContentType = channels.ContentShare
		}
	}
	if msg.ReplyTo != nil && msg.ReplyTo.Story != nil && len(ev.Media) == 0 {
		ev.ContentType = channels.ContentStoryReply
	}
	ev.Text = clip(ev.Text, MaxText)
	if strings.TrimSpace(ev.Text) == "" && len(ev.Media) == 0 {
		ev.ContentType = channels.ContentUnsupported
		ev.EventID = msg.MID + ":unsupported"
	}
	return ev
}

func mediaClass(a attachment) (class, content string) {
	switch a.Type {
	case "story_mention":
		return "image", channels.ContentStoryMention
	case "image":
		if a.Payload.StickerID != 0 {
			return "sticker", channels.ContentSticker
		}
		return "image", channels.ContentImage
	case "audio":
		return "audio", channels.ContentAudio
	case "video":
		return "video", channels.ContentVideo
	}
	return "document", channels.ContentDocument
}

func valid(ev channels.InboundEvent, kind string) ([]channels.InboundEvent, string) {
	if ev.Validate() != nil {
		return nil, "dropped"
	}
	return []channels.InboundEvent{ev}, kind
}
