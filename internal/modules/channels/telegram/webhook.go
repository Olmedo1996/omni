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
	metric.WithDescription("Telegram updates by kind (message|reaction|ignored|dropped)."))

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
func (Adapter) Receive(credentials map[string]string, header http.Header, body []byte, now time.Time) ([]channels.InboundEvent, error) {
	secret := credentials[CredWebhookSecret]
	got := header.Get(HeaderSecret)
	if secret == "" || subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
		return nil, channels.ErrUnauthorized
	}
	return ParseAt(body, now)
}

// WebhookAnswer implements the channels answerer: Telegram takes one Bot API call in the
// answer to its webhook, so a tap on a button is answered (answerCallbackQuery) without a
// request of its own and the app stops showing that it waits (spec 0062 §5).
func (Adapter) WebhookAnswer(events []channels.InboundEvent) []byte {
	for _, e := range events {
		if id, ok := strings.CutPrefix(e.EventID, callbackPrefix); ok && id != "" {
			b, err := json.Marshal(map[string]string{"method": "answerCallbackQuery", "callback_query_id": id})
			if err != nil {
				return nil
			}
			return b
		}
	}
	return nil
}

// callbackPrefix starts the event id of a tap on a button: a callback query id is unique
// per bot, and never looks like a MessageRef.
const callbackPrefix = "cb:"

// ---- payload ----

// Update is the part of a Bot API Update omni reads.
type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message,omitempty"`
	// EditedMessage: the person changed the text or caption of a message (spec 0055).
	EditedMessage *Message `json:"edited_message,omitempty"`
	// MessageReaction: a person changed its reactions to a message (spec 0045).
	MessageReaction *MessageReaction `json:"message_reaction,omitempty"`
	// CallbackQuery: a person tapped a button of a message with options (spec 0062).
	CallbackQuery *CallbackQuery `json:"callback_query,omitempty"`
}

// CallbackQuery is the part of a Bot API CallbackQuery omni reads.
type CallbackQuery struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Message *Message `json:"message,omitempty"`
	Data    string   `json:"data,omitempty"`
}

// MessageReaction is the part of a Bot API MessageReactionUpdated omni reads.
type MessageReaction struct {
	Chat        Chat           `json:"chat"`
	MessageID   int64          `json:"message_id"`
	User        *User          `json:"user,omitempty"`
	Date        int64          `json:"date"`
	NewReaction []ReactionType `json:"new_reaction"`
}

// ReactionType is a Bot API reaction: an emoji, or a custom or paid one omni cannot show.
type ReactionType struct {
	Type  string `json:"type"`
	Emoji string `json:"emoji,omitempty"`
}

// Chat is the part of a Bot API Chat omni reads.
type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

// Message is the part of a Bot API Message omni reads.
type Message struct {
	MessageID int64 `json:"message_id"`
	From      *User `json:"from,omitempty"`
	Chat      Chat  `json:"chat"`
	Date      int64 `json:"date"`
	// EditDate is when an edited message last changed (edited_message only).
	EditDate int64  `json:"edit_date,omitempty"`
	Text     string `json:"text,omitempty"`
	Caption  string `json:"caption,omitempty"`
	// ReplyToMessage is the message this one answers (spec 0055); only its id is read.
	ReplyToMessage *struct {
		MessageID int64 `json:"message_id"`
	} `json:"reply_to_message,omitempty"`
	Photo     []file `json:"photo,omitempty"`
	Video     *file  `json:"video,omitempty"`
	VideoNote *file  `json:"video_note,omitempty"`
	Animation *file  `json:"animation,omitempty"`
	Voice     *file  `json:"voice,omitempty"`
	Audio     *file  `json:"audio,omitempty"`
	Document  *file  `json:"document,omitempty"`
	Sticker   *file  `json:"sticker,omitempty"`
	Location  *place `json:"location,omitempty"`
	Venue     *struct {
		Location place  `json:"location"`
		Title    string `json:"title"`
		Address  string `json:"address"`
	} `json:"venue,omitempty"`
	Contact *struct {
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	} `json:"contact,omitempty"`
	// ReplyMarkup is the keyboard of a message the bot sent (in a callback query).
	ReplyMarkup *struct {
		InlineKeyboard [][]struct {
			Text         string `json:"text"`
			CallbackData string `json:"callback_data"`
		} `json:"inline_keyboard"`
	} `json:"reply_markup,omitempty"`
}

// file is any Bot API file object omni reads: PhotoSize, Video, VideoNote, Animation,
// Voice, Audio, Document and Sticker share these fields.
type file struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	FileSize int64  `json:"file_size,omitempty"`
	Width    int64  `json:"width,omitempty"`
	Height   int64  `json:"height,omitempty"`
	Emoji    string `json:"emoji,omitempty"`
}

type place struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// media is a file as an inbound file of the given class, or nil without an id.
func (f *file) media(class string) []channels.InboundMedia {
	if f == nil || f.FileID == "" || len(f.FileID) > channels.MaxMediaRefLen {
		return nil
	}
	mt, _, _ := strings.Cut(f.MimeType, ";")
	size := f.FileSize
	if size < 0 {
		size = 0
	}
	return []channels.InboundMedia{{
		Ref: f.FileID, Filename: clip(f.FileName, 255),
		MimeType: clip(strings.TrimSpace(mt), channels.MaxCodeLen), Size: size, Class: class,
	}}
}

// largest is the biggest size of a photo: Telegram sends several, the original last.
func largest(sizes []file) *file {
	var best *file
	for i := range sizes {
		f := &sizes[i]
		if best == nil || f.Width*f.Height > best.Width*best.Height ||
			(f.Width*f.Height == best.Width*best.Height && f.FileSize >= best.FileSize) {
			best = f
		}
	}
	return best
}

// Parse turns one update into events. Only "message", "edited_message" and "message_reaction"
// updates of private chats become an event; everything else (groups, channels, service-only messages without a sender)
// is counted and dropped. A body that is not an update is malformed.
func Parse(body []byte) ([]channels.InboundEvent, error) {
	return ParseAt(body, time.Now().UTC())
}

// ParseAt is Parse with the time a tap on a button happened (a callback query has none).
func ParseAt(body []byte, now time.Time) ([]channels.InboundEvent, error) {
	var u Update
	if err := json.Unmarshal(body, &u); err != nil || u.UpdateID <= 0 {
		return nil, channels.ErrMalformed
	}
	if q := u.CallbackQuery; q != nil && u.Message == nil {
		ev, ok := callbackEvent(*q, now)
		if !ok {
			count("dropped")
			return nil, nil
		}
		count("option")
		return []channels.InboundEvent{ev}, nil
	}
	if r := u.MessageReaction; r != nil && u.Message == nil {
		ev, ok := reactionEvent(*r)
		if !ok {
			count("dropped")
			return nil, nil
		}
		count("reaction")
		return []channels.InboundEvent{ev}, nil
	}
	if e := u.EditedMessage; e != nil && u.Message == nil {
		ev, ok := editEvent(*e)
		if !ok {
			count("dropped")
			return nil, nil
		}
		count("edit")
		return []channels.InboundEvent{ev}, nil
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
	content(&ev, m)
	if r := m.ReplyToMessage; r != nil && r.MessageID > 0 {
		ev.ReplyTo = MessageRef(m.Chat.ID, r.MessageID)
	}
	ev.Text = clip(ev.Text, MaxText)
	if ev.Validate() != nil {
		return channels.InboundEvent{}, false
	}
	return ev, true
}

// callbackEvent is a tap of the contact on a button of a message omni sent (spec 0062):
// the button's text is what the contact said, its data the option.
func callbackEvent(q CallbackQuery, now time.Time) (channels.InboundEvent, bool) {
	m := q.Message
	if q.ID == "" || len(q.ID) > 200 || m == nil || m.Chat.Type != "private" || q.From.IsBot || q.From.ID <= 0 || q.Data == "" {
		return channels.InboundEvent{}, false
	}
	var text string
	if m.ReplyMarkup != nil {
		for _, row := range m.ReplyMarkup.InlineKeyboard {
			for _, b := range row {
				if b.CallbackData == q.Data && text == "" {
					text = b.Text
				}
			}
		}
	}
	if strings.TrimSpace(text) == "" {
		return channels.InboundEvent{}, false
	}
	id := callbackPrefix + q.ID
	ev := channels.InboundEvent{
		EventID: id, Kind: channels.KindMessage, ContactRef: itoa(q.From.ID), ContactName: contactName(q.From),
		MessageID: id, Text: clip(text, MaxText), OccurredAt: now.UTC(), OptionRef: channels.OptionRef(q.Data),
	}
	if m.MessageID > 0 {
		ev.ReplyTo = MessageRef(m.Chat.ID, m.MessageID)
	}
	if ev.Validate() != nil {
		return channels.InboundEvent{}, false
	}
	return ev, true
}

// editEvent is the contact's new text of a message of its private chat (spec 0055): only
// the text or the caption is taken, and each change of it is its own receipt.
func editEvent(m Message) (channels.InboundEvent, bool) {
	if m.Chat.Type != "private" || m.From == nil || m.From.IsBot || m.From.ID <= 0 || m.MessageID <= 0 || m.EditDate <= 0 {
		return channels.InboundEvent{}, false
	}
	text := m.Text
	if text == "" {
		text = m.Caption
	}
	text = clip(text, MaxText)
	if strings.TrimSpace(text) == "" {
		return channels.InboundEvent{}, false
	}
	ref := MessageRef(m.Chat.ID, m.MessageID)
	ev := channels.InboundEvent{
		EventID:     ref + ":edit:" + itoa(m.EditDate),
		Kind:        channels.KindEdit,
		ContactRef:  itoa(m.From.ID),
		ContactName: contactName(*m.From),
		MessageID:   ref,
		Text:        text,
		OccurredAt:  time.Unix(m.EditDate, 0).UTC(),
	}
	if ev.Validate() != nil {
		return channels.InboundEvent{}, false
	}
	return ev, true
}

// reactionEvent is the contact's reaction in its private chat: the first emoji of the new
// reactions, or none (removed). Omni keeps one reaction per contact, and a custom or paid
// reaction has no emoji to show, so it counts as none.
func reactionEvent(r MessageReaction) (channels.InboundEvent, bool) {
	if r.Chat.Type != "private" || r.User == nil || r.User.IsBot || r.User.ID <= 0 || r.MessageID <= 0 || r.Date <= 0 {
		return channels.InboundEvent{}, false
	}
	emoji := ""
	for _, t := range r.NewReaction {
		if t.Type == "emoji" && t.Emoji != "" {
			emoji = t.Emoji
			break
		}
	}
	ref := MessageRef(r.Chat.ID, r.MessageID)
	ev := channels.InboundEvent{
		EventID:     ref + ":reaction:" + itoa(r.Date) + ":" + emoji,
		Kind:        channels.KindReaction,
		ContactRef:  itoa(r.User.ID),
		ContactName: contactName(*r.User),
		MessageID:   ref,
		Text:        emoji,
		OccurredAt:  time.Unix(r.Date, 0).UTC(),
	}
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

// content fills the content type, the text, the files and the place of a message (spec
// 0021 §5.3, spec 0029). Order matters: an animation also carries a document, and a venue
// also carries a location. A file's text is only its caption: the file card shows the name.
func content(ev *channels.InboundEvent, m Message) {
	ev.Text = m.Caption
	switch {
	case m.Text != "":
		ev.ContentType, ev.Text = channels.ContentText, m.Text
	case len(m.Photo) > 0:
		ev.ContentType, ev.Media = channels.ContentImage, largest(m.Photo).media("image")
		if ev.Media != nil && ev.Media[0].MimeType == "" {
			ev.Media[0].MimeType = "image/jpeg" // Telegram re-encodes photos as JPEG
		}
	case m.Animation != nil:
		ev.ContentType, ev.Media = channels.ContentVideo, m.Animation.media("animation")
	case m.Video != nil:
		ev.ContentType, ev.Media = channels.ContentVideo, m.Video.media("video")
	case m.VideoNote != nil:
		ev.ContentType, ev.Media = channels.ContentVideo, m.VideoNote.media("video_note")
	case m.Voice != nil:
		ev.ContentType, ev.Media = channels.ContentAudio, m.Voice.media("voice")
	case m.Audio != nil:
		ev.ContentType, ev.Media = channels.ContentAudio, m.Audio.media("audio")
	case m.Document != nil:
		ev.ContentType, ev.Media = channels.ContentDocument, m.Document.media("document")
	case m.Sticker != nil:
		// The emoji stays as the text: animated stickers have no picture a browser shows.
		ev.ContentType, ev.Text, ev.Media = channels.ContentSticker, m.Sticker.Emoji, m.Sticker.media("sticker")
	case m.Venue != nil:
		v := m.Venue
		ev.ContentType, ev.Text = channels.ContentLocation, joinNonEmpty(", ", v.Title, v.Address)
		ev.Location = channels.NewLocation(v.Location.Latitude, v.Location.Longitude, v.Title, v.Address)
	case m.Location != nil:
		l := m.Location
		ev.ContentType = channels.ContentLocation
		ev.Text = strconv.FormatFloat(l.Latitude, 'f', 6, 64) + "," + strconv.FormatFloat(l.Longitude, 'f', 6, 64)
		ev.Location = channels.NewLocation(l.Latitude, l.Longitude, "", "")
	case m.Contact != nil:
		ev.ContentType, ev.Text = channels.ContentContacts, strings.TrimSpace(m.Contact.FirstName+" "+m.Contact.LastName)
	default:
		ev.ContentType = channels.ContentUnsupported
	}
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
