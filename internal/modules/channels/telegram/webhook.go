package telegram

import (
	"context"
	"crypto/subtle"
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

// HeaderSecret is where Telegram puts the secret_token given to setWebhook.
const HeaderSecret = "X-Telegram-Bot-Api-Secret-Token" //nolint:gosec // a header name, not a credential

// MaxText bounds the text of an inbound event (messages.body allows 20000).
const MaxText = 20000

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/channels/telegram")

var webhookUpdates, _ = meter.Int64Counter("omni.telegram.webhook.updates",
	metric.WithDescription("Telegram updates by kind (message|ignored|dropped)."))

func count(kind string) {
	webhookUpdates.Add(context.Background(), 1, metric.WithAttributes(attribute.String("kind", kind)))
}

// Adapter is the channels adapter of Telegram: it checks the secret header and turns an
// update into provider-neutral events. It is pure: no network, no database, no logs.
type Adapter struct{}

var _ channels.Adapter = Adapter{}

// Key implements channels.Adapter.
func (Adapter) Key() string { return Key }

// Receive implements channels.Adapter. Telegram signs nothing; the secret header, compared
// in constant time, is what proves the update comes from the bot's registration (spec
// 0021 §5.2). The URL token already chose the connection.
func (Adapter) Receive(credentials map[string]string, header http.Header, body []byte, _ time.Time) ([]channels.InboundEvent, error) {
	secret := credentials[CredWebhookSecret]
	got := header.Get(HeaderSecret)
	if secret == "" || subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
		return nil, channels.ErrUnauthorized
	}
	return Parse(body)
}

// ---- payload ----

// Update is the part of a Bot API Update omni reads.
type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message,omitempty"`
}

// Chat is the part of a Bot API Chat omni reads.
type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

// Message is the part of a Bot API Message omni reads.
type Message struct {
	MessageID int64  `json:"message_id"`
	From      *User  `json:"from,omitempty"`
	Chat      Chat   `json:"chat"`
	Date      int64  `json:"date"`
	Text      string `json:"text,omitempty"`
	Caption   string `json:"caption,omitempty"`
	Photo     []file `json:"photo,omitempty"`
	Video     *file  `json:"video,omitempty"`
	VideoNote *file  `json:"video_note,omitempty"`
	Animation *file  `json:"animation,omitempty"`
	Voice     *file  `json:"voice,omitempty"`
	Audio     *audio `json:"audio,omitempty"`
	Document  *file  `json:"document,omitempty"`
	Sticker   *struct {
		Emoji string `json:"emoji"`
	} `json:"sticker,omitempty"`
	Location *struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"location,omitempty"`
	Venue *struct {
		Title   string `json:"title"`
		Address string `json:"address"`
	} `json:"venue,omitempty"`
	Contact *struct {
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	} `json:"contact,omitempty"`
}

type file struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name,omitempty"`
}

type audio struct {
	FileID    string `json:"file_id"`
	FileName  string `json:"file_name,omitempty"`
	Title     string `json:"title,omitempty"`
	Performer string `json:"performer,omitempty"`
}

// Parse turns one update into events. Only "message" updates of private chats become an
// event; everything else (groups, channels, edits, service-only messages without a sender)
// is counted and dropped. A body that is not an update is malformed.
func Parse(body []byte) ([]channels.InboundEvent, error) {
	var u Update
	if err := json.Unmarshal(body, &u); err != nil || u.UpdateID <= 0 {
		return nil, channels.ErrMalformed
	}
	if u.Message == nil {
		count("ignored")
		return nil, nil
	}
	ev, ok := messageEvent(*u.Message)
	if !ok {
		count("dropped")
		return nil, nil
	}
	count("message")
	return []channels.InboundEvent{ev}, nil
}

// MessageRef is the provider id of a message: message_id is only unique within its chat
// (spec 0021 §5.3), and the update_id is not stable, so the chat goes first.
func MessageRef(chatID, messageID int64) string { return itoa(chatID) + ":" + itoa(messageID) }

func messageEvent(m Message) (channels.InboundEvent, bool) {
	if m.Chat.Type != "private" || m.From == nil || m.From.IsBot || m.From.ID <= 0 ||
		m.MessageID <= 0 || m.Date <= 0 { // message_id 0: an ephemeral or scheduled message
		return channels.InboundEvent{}, false
	}
	ref := MessageRef(m.Chat.ID, m.MessageID)
	ev := channels.InboundEvent{
		EventID:     ref,
		Kind:        channels.KindMessage,
		ContactRef:  itoa(m.From.ID),
		ContactName: contactName(*m.From),
		MessageID:   ref,
		OccurredAt:  time.Unix(m.Date, 0).UTC(),
	}
	ev.ContentType, ev.Text = content(m)
	ev.Text = clip(ev.Text, MaxText)
	if ev.Validate() != nil {
		return channels.InboundEvent{}, false
	}
	return ev, true
}

func contactName(u User) string {
	if n := clip(strings.TrimSpace(u.FirstName+" "+u.LastName), 200); n != "" {
		return n
	}
	if u.Username != "" {
		return clip("@"+u.Username, 200)
	}
	return ""
}

// content maps a message to a content type and its text (spec 0021 §5.3). Order matters:
// an animation also carries a document.
func content(m Message) (string, string) {
	switch {
	case m.Text != "":
		return channels.ContentText, m.Text
	case len(m.Photo) > 0:
		return channels.ContentImage, m.Caption
	case m.Animation != nil, m.Video != nil, m.VideoNote != nil:
		return channels.ContentVideo, m.Caption
	case m.Voice != nil:
		return channels.ContentAudio, m.Caption
	case m.Audio != nil:
		return channels.ContentAudio, firstNonEmpty(m.Caption, strings.TrimSpace(m.Audio.Performer+" "+m.Audio.Title), m.Audio.FileName)
	case m.Document != nil:
		return channels.ContentDocument, firstNonEmpty(m.Caption, m.Document.FileName)
	case m.Sticker != nil:
		return channels.ContentSticker, m.Sticker.Emoji
	case m.Venue != nil:
		return channels.ContentLocation, joinNonEmpty(", ", m.Venue.Title, m.Venue.Address)
	case m.Location != nil:
		return channels.ContentLocation, strconv.FormatFloat(m.Location.Latitude, 'f', 6, 64) + "," +
			strconv.FormatFloat(m.Location.Longitude, 'f', 6, 64)
	case m.Contact != nil:
		return channels.ContentContacts, strings.TrimSpace(m.Contact.FirstName + " " + m.Contact.LastName)
	}
	return channels.ContentUnsupported, m.Caption
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

func joinNonEmpty(sep string, ss ...string) string {
	var out []string
	for _, s := range ss {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, sep)
}
