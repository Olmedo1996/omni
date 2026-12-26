package telegram

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// Errors of a send that never reached Telegram.
var (
	ErrBadRecipient = errors.New("telegram: invalid recipient")
	ErrBadText      = errors.New("telegram: text must have 1 to 4096 characters")
)

var chatID = regexp.MustCompile(`^-?[0-9]{1,20}$`)

// Sender sends from one connected bot.
type Sender struct {
	API   *Client
	Token string
	// HTML sends text and captions with parse_mode HTML (spec 0039): the caller passes the
	// subset of HTML the Bot API reads, with everything else escaped.
	HTML bool
	// ReplyTo is the omni ref ("chat:message") of the message a text or a file answers (spec
	// 0055); a message of another chat is not quoted. Empty quotes nothing.
	ReplyTo string
}

// replyTo is the Bot API reply_parameters for ReplyTo in chat, or nil. A quoted message
// Telegram no longer has still sends the text (allow_sending_without_reply).
func (s Sender) replyTo(chat string) map[string]any {
	c, m, ok := strings.Cut(s.ReplyTo, ":")
	if !ok || c != chat {
		return nil
	}
	id, err := strconv.ParseInt(m, 10, 64)
	if err != nil || id <= 0 {
		return nil
	}
	return map[string]any{"message_id": id, "allow_sending_without_reply": true}
}

type sentMessage struct {
	MessageID int64 `json:"message_id"`
	Chat      Chat  `json:"chat"`
}

// SendText sends text (plain unless HTML is set, so nothing the agent types is read as
// markup by accident, and no link preview) to the private chat of the contact. It returns the provider id of
// the message, in the same form as inbound ones (MessageRef). Errors are *Error (see
// Class) or one of the errors above.
func (s Sender) SendText(ctx context.Context, contactRef, text string) (_ string, err error) {
	contactRef = strings.TrimSpace(contactRef)
	if !chatID.MatchString(contactRef) {
		return "", ErrBadRecipient
	}
	id, perr := strconv.ParseInt(contactRef, 10, 64)
	if perr != nil {
		return "", ErrBadRecipient
	}
	// Telegram counts UTF-16 code units; an emoji is two.
	if strings.TrimSpace(text) == "" || !utf8.ValidString(text) || len(utf16.Encode([]rune(text))) > MaxTextLen {
		return "", ErrBadText
	}
	defer func(start time.Time) { observeSend(ctx, start, err) }(time.Now())
	body := map[string]any{
		"chat_id":              id,
		"text":                 text,
		"link_preview_options": map[string]any{"is_disabled": true},
	}
	if s.HTML {
		body["parse_mode"] = "HTML"
	}
	if r := s.replyTo(contactRef); r != nil {
		body["reply_parameters"] = r
	}
	var out sentMessage
	if err := s.API.call(ctx, s.Token, "sendMessage", body, &out, true); err != nil {
		return "", err
	}
	if out.MessageID <= 0 {
		// 2xx without an id: Telegram may have sent it.
		return "", &Error{Class: ClassUnknown, Status: 200}
	}
	chat := out.Chat.ID
	if chat == 0 {
		chat = id
	}
	return MessageRef(chat, out.MessageID), nil
}

// SendReaction sets the bot's reaction to a message of the contact's chat (spec 0045);
// an empty emoji removes it. messageRef is the message's provider id (MessageRef). The
// Bot API writes some emoji without the variation selector (❤ for ❤️), so it is dropped.
// Setting a reaction is idempotent, so a retry is harmless.
func (s Sender) SendReaction(ctx context.Context, messageRef, emoji string) (err error) {
	chatPart, msgPart, ok := strings.Cut(messageRef, ":")
	if !ok || !chatID.MatchString(chatPart) {
		return ErrBadRecipient
	}
	chat, cerr := strconv.ParseInt(chatPart, 10, 64)
	msg, merr := strconv.ParseInt(msgPart, 10, 64)
	if cerr != nil || merr != nil || msg <= 0 || len(emoji) > 32 {
		return ErrBadRecipient
	}
	defer func(start time.Time) { observeSend(ctx, start, err) }(time.Now())
	reaction := []map[string]any{}
	if e := strings.ReplaceAll(emoji, "\ufe0f", ""); e != "" {
		reaction = append(reaction, map[string]any{"type": "emoji", "emoji": e})
	}
	body := map[string]any{"chat_id": chat, "message_id": msg, "reaction": reaction}
	return s.API.call(ctx, s.Token, "setMessageReaction", body, nil, false)
}
