// Package telegramtest is a fake of the Telegram Bot API for tests and local trials (spec
// 0021 §11): the methods omni calls (getMe, setWebhook, getWebhookInfo, sendMessage,
// getFile and the file downloads, sendPhoto and the other file sends, editMessageText,
// deleteMessage) and
// the updates Telegram posts to a registered webhook with its secret header. It keeps
// everything in memory and is safe for concurrent use. Never use it against real data.
package telegramtest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HeaderSecret is the header Telegram puts the webhook secret in.
const HeaderSecret = "X-Telegram-Bot-Api-Secret-Token" //nolint:gosec // a header name, not a credential

// Bot is a bot the fake knows, with its token ("<ID>:<secret>").
type Bot struct {
	ID        int64
	Token     string
	Username  string
	FirstName string
}

// Webhook is what setWebhook registered for a bot.
type Webhook struct {
	URL            string
	Secret         string
	AllowedUpdates []string
}

// Sent is one message the fake accepted on sendMessage.
type Sent struct {
	BotID     int64
	ChatID    int64
	MessageID int64
	Text      string
	ParseMode string
	// ReplyTo is the message_id of reply_parameters: the message it answers (spec 0055).
	ReplyTo int64
	Preview bool // link preview left enabled
	// Method is the Bot API method (sendMessage, sendPhoto, sendDocument…).
	Method string
	// Keyboard is the inline keyboard of a message with options (spec 0062), one button
	// per row.
	Keyboard []Button
	// Caption, Filename, MimeType and File of a file send.
	Caption  string
	Filename string
	MimeType string
	File     []byte
}

// Button is an inline keyboard button as sent.
type Button struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

// Tap builds the callback query of the user tapping the button with data on a message the
// bot sent (spec 0062). The message carries its keyboard, as Telegram sends it.
func (t *Telegram) Tap(from From, s Sent, data string) []byte {
	t.mu.Lock()
	t.nextUpd++
	upd := t.nextUpd
	t.mu.Unlock()
	rows := make([][]Button, len(s.Keyboard))
	for i, b := range s.Keyboard {
		rows[i] = []Button{b}
	}
	user := map[string]any{"id": from.ID, "is_bot": false, "first_name": from.FirstName}
	msg := map[string]any{
		"message_id": s.MessageID, "date": time.Now().Unix(), "text": s.Text,
		"chat":         map[string]any{"id": s.ChatID, "type": "private"},
		"reply_markup": map[string]any{"inline_keyboard": rows},
	}
	b, _ := json.Marshal(map[string]any{"update_id": upd, "callback_query": map[string]any{
		"id": "cbq" + strconv.FormatInt(upd, 10), "from": user, "message": msg, "chat_instance": "1", "data": data,
	}})
	return b
}

// File is a file a customer sent, which getFile and the download hand out.
type File struct {
	ID       string
	Body     []byte
	MimeType string
	// TooBig makes getFile refuse it as Telegram does for files over 20 MB.
	TooBig bool
}

// From is the sender of an inbound message.
type From struct {
	ID        int64
	FirstName string
	LastName  string
	Username  string
}

// Telegram is the fake. Create it with New, serve it with httptest.NewServer(t) and point
// TELEGRAM_API_BASE_URL at it.
type Telegram struct {
	mu       sync.Mutex
	bots     map[string]Bot // by token
	revoked  map[string]bool
	hooks    map[int64]Webhook
	blocked  map[int64]bool // chats that blocked the bot
	sent     []Sent
	attempts int
	nextMsg  map[int64]int64 // message ids are per chat
	nextUpd  int64
	refuse   bool                // setWebhook answers 400 (a URL Telegram cannot use)
	hookErr  map[int64]HookError // what getWebhookInfo reports of delivery, by bot
	fail5xx  int                 // next sendMessage calls answer 502
	files    map[string]File
	// reactions are the bot's reactions by "chat:message" (spec 0045); refuseReaction makes
	// setMessageReaction answer 400 REACTION_INVALID.
	reactions      map[string]string
	refuseReaction bool
	// Spec 0055: edits and deletions of the bot's messages; refuseChange makes both answer
	// 400 as Telegram does for a message too old.
	edits        []Edit
	deleted      map[string]bool
	refuseChange bool
}

// Edit is one editMessageText the fake accepted.
type Edit struct {
	ChatID, MessageID int64
	Text, ParseMode   string
}

// New returns a fake that knows the given bots.
func New(bots ...Bot) *Telegram {
	t := &Telegram{bots: map[string]Bot{}, revoked: map[string]bool{}, hooks: map[int64]Webhook{},
		blocked: map[int64]bool{}, nextMsg: map[int64]int64{}, hookErr: map[int64]HookError{}}
	for _, b := range bots {
		t.bots[b.Token] = b
	}
	return t
}

// Revoke makes the fake refuse (true) or accept again (false) a token, as when it is
// revoked in BotFather.
func (t *Telegram) Revoke(token string, revoked bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.revoked[token] = revoked
}

// Block makes a chat refuse the bot's messages with 403, as when the user blocks the bot.
func (t *Telegram) Block(chatID int64, blocked bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.blocked[chatID] = blocked
}

// RefuseWebhooks makes setWebhook answer 400, as Telegram does for a URL it cannot use.
func (t *Telegram) RefuseWebhooks(refuse bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.refuse = refuse
}

// HookError is what getWebhookInfo reports of the deliveries of a bot's webhook.
type HookError struct {
	// LastErrorAt is when Telegram last failed to deliver (zero: never).
	LastErrorAt time.Time
	// Pending is the number of updates waiting to be delivered.
	Pending int
}

// SetHookError makes getWebhookInfo report delivery trouble for a bot (spec 0023).
func (t *Telegram) SetHookError(botID int64, e HookError) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.hookErr[botID] = e
}

// MoveWebhook replaces a bot's webhook URL, as when someone calls setWebhook with another
// tool (spec 0023). An empty url removes it.
func (t *Telegram) MoveWebhook(botID int64, url string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	h := t.hooks[botID]
	h.URL = url
	t.hooks[botID] = h
}

// SetAllowedUpdates changes what the bot's webhook is registered for, as a registration
// made before omni asked for reactions (spec 0045 §13).
func (t *Telegram) SetAllowedUpdates(botID int64, updates []string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	h := t.hooks[botID]
	h.AllowedUpdates = updates
	t.hooks[botID] = h
}

// FailSends makes the next n sendMessage calls answer 502.
func (t *Telegram) FailSends(n int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fail5xx = n
}

// Webhook returns what a bot registered, if anything.
func (t *Telegram) Webhook(botID int64) (Webhook, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	w, ok := t.hooks[botID]
	return w, ok
}

// Sent returns a copy of the messages sent so far.
func (t *Telegram) Sent() []Sent {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Sent(nil), t.sent...)
}

// SendAttempts counts every sendMessage call, answered or not.
func (t *Telegram) SendAttempts() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.attempts
}

// ServeHTTP implements http.Handler for POST /bot<token>/<method>.
func (t *Telegram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if rest, ok := strings.CutPrefix(r.URL.Path, "/file/bot"); ok && r.Method == http.MethodGet {
		t.download(w, rest)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/bot")
	token, method, ok2 := strings.Cut(rest, "/")
	if !ok || !ok2 || r.Method != http.MethodPost {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	t.mu.Lock()
	bot, known := t.bots[token]
	revoked := t.revoked[token]
	t.mu.Unlock()
	if !known {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	if revoked {
		writeError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	switch method {
	case "sendPhoto", "sendVideo", "sendAudio", "sendVoice", "sendDocument":
		t.sendFile(w, r, bot, method)
		return
	}
	// Like Telegram, a method without parameters may come without a body.
	var body map[string]json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "Bad Request: invalid JSON")
		return
	}
	switch method {
	case "getMe":
		writeResult(w, map[string]any{"id": bot.ID, "is_bot": true, "first_name": bot.FirstName, "username": bot.Username})
	case "setWebhook":
		t.setWebhook(w, bot, body)
	case "getWebhookInfo":
		h, _ := t.Webhook(bot.ID)
		t.mu.Lock()
		he := t.hookErr[bot.ID]
		t.mu.Unlock()
		info := map[string]any{"url": h.URL, "has_custom_certificate": false, "pending_update_count": he.Pending}
		if h.URL != "" && len(h.AllowedUpdates) > 0 {
			info["allowed_updates"] = h.AllowedUpdates
		}
		if !he.LastErrorAt.IsZero() {
			info["last_error_date"] = he.LastErrorAt.Unix()
			info["last_error_message"] = "Connection timed out"
		}
		writeResult(w, info)
	case "sendMessage":
		t.send(w, bot, body)
	case "setMessageReaction":
		t.setReaction(w, body)
	case "editMessageText":
		t.edit(w, body)
	case "deleteMessage":
		t.remove(w, body)
	case "getFile":
		var id string
		_ = json.Unmarshal(body["file_id"], &id)
		t.getFile(w, id)
	default:
		writeError(w, http.StatusNotFound, "Not Found: method not found")
	}
}

// AddFile stores a file a customer sent, for getFile and its download.
func (t *Telegram) AddFile(f File) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.files == nil {
		t.files = map[string]File{}
	}
	t.files[f.ID] = f
}

func (t *Telegram) getFile(w http.ResponseWriter, id string) {
	t.mu.Lock()
	f, ok := t.files[id]
	t.mu.Unlock()
	switch {
	case !ok:
		writeError(w, http.StatusBadRequest, "Bad Request: invalid file_id")
	case f.TooBig:
		writeError(w, http.StatusBadRequest, "Bad Request: file is too big")
	default:
		writeResult(w, map[string]any{"file_id": f.ID, "file_unique_id": "u" + f.ID, "file_size": len(f.Body),
			"file_path": "documents/" + f.ID})
	}
}

// download serves GET /file/bot<token>/<path>.
func (t *Telegram) download(w http.ResponseWriter, rest string) {
	token, path, _ := strings.Cut(rest, "/")
	id, ok := strings.CutPrefix(path, "documents/")
	t.mu.Lock()
	_, known := t.bots[token]
	revoked := t.revoked[token]
	f, has := t.files[id]
	t.mu.Unlock()
	if !known || revoked || !ok || !has {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(f.Body)))
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(f.Body)
}

var fileField = map[string]string{"sendPhoto": "photo", "sendVideo": "video", "sendAudio": "audio",
	"sendVoice": "voice", "sendDocument": "document"}

func (t *Telegram) sendFile(w http.ResponseWriter, r *http.Request, bot Bot, method string) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	if err := r.ParseMultipartForm(64 << 20); err != nil { //nolint:gosec // bounded by MaxBytesReader above
		writeError(w, http.StatusBadRequest, "Bad Request: invalid form")
		return
	}
	chat, err := strconv.ParseInt(r.FormValue("chat_id"), 10, 64)
	f, h, ferr := r.FormFile(fileField[method])
	if err != nil || ferr != nil {
		writeError(w, http.StatusBadRequest, "Bad Request: there is no file in the request")
		return
	}
	defer func() { _ = f.Close() }()
	body, err := io.ReadAll(f)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Bad Request: invalid file")
		return
	}
	s := Sent{BotID: bot.ID, ChatID: chat, Method: method, Caption: r.FormValue("caption"), Filename: h.Filename,
		MimeType: h.Header.Get("Content-Type"), File: body}
	t.mu.Lock()
	t.attempts++
	if t.fail5xx > 0 {
		t.fail5xx--
		t.mu.Unlock()
		writeError(w, http.StatusBadGateway, "Bad Gateway")
		return
	}
	if blocked := t.blocked[chat]; blocked || chat <= 0 {
		t.mu.Unlock()
		if blocked {
			writeError(w, http.StatusForbidden, "Forbidden: bot was blocked by the user")
			return
		}
		writeError(w, http.StatusBadRequest, "Bad Request: chat not found")
		return
	}
	t.nextMsg[chat]++
	s.MessageID = t.nextMsg[chat]
	t.sent = append(t.sent, s)
	t.mu.Unlock()
	writeResult(w, map[string]any{"message_id": s.MessageID, "date": time.Now().Unix(),
		"chat": map[string]any{"id": chat, "type": "private"}})
}

func (t *Telegram) setWebhook(w http.ResponseWriter, bot Bot, body map[string]json.RawMessage) {
	var h Webhook
	_ = json.Unmarshal(body["url"], &h.URL)
	_ = json.Unmarshal(body["secret_token"], &h.Secret)
	_ = json.Unmarshal(body["allowed_updates"], &h.AllowedUpdates)
	t.mu.Lock()
	refuse := t.refuse
	t.mu.Unlock()
	if refuse || (!strings.HasPrefix(h.URL, "https://") && !strings.HasPrefix(h.URL, "http://")) {
		writeError(w, http.StatusBadRequest, "Bad Request: bad webhook: An HTTPS URL must be provided for webhook")
		return
	}
	t.mu.Lock()
	t.hooks[bot.ID] = h
	t.mu.Unlock()
	writeResult(w, true)
}

func (t *Telegram) send(w http.ResponseWriter, bot Bot, body map[string]json.RawMessage) {
	var s Sent
	_ = json.Unmarshal(body["chat_id"], &s.ChatID)
	_ = json.Unmarshal(body["text"], &s.Text)
	_ = json.Unmarshal(body["parse_mode"], &s.ParseMode)
	var rp struct {
		MessageID int64 `json:"message_id"`
	}
	_ = json.Unmarshal(body["reply_parameters"], &rp)
	s.ReplyTo = rp.MessageID
	var lp struct {
		IsDisabled bool `json:"is_disabled"`
	}
	_ = json.Unmarshal(body["link_preview_options"], &lp)
	s.Preview = !lp.IsDisabled
	var rm struct {
		InlineKeyboard [][]Button `json:"inline_keyboard"`
	}
	_ = json.Unmarshal(body["reply_markup"], &rm)
	for _, row := range rm.InlineKeyboard {
		s.Keyboard = append(s.Keyboard, row...)
	}
	s.BotID = bot.ID
	s.Method = "sendMessage"

	t.mu.Lock()
	t.attempts++
	if t.fail5xx > 0 {
		t.fail5xx--
		t.mu.Unlock()
		writeError(w, http.StatusBadGateway, "Bad Gateway")
		return
	}
	blocked := t.blocked[s.ChatID]
	if s.ChatID <= 0 || blocked || s.Text == "" {
		t.mu.Unlock()
		switch {
		case blocked:
			writeError(w, http.StatusForbidden, "Forbidden: bot was blocked by the user")
		case s.Text == "":
			writeError(w, http.StatusBadRequest, "Bad Request: message text is empty")
		default:
			writeError(w, http.StatusBadRequest, "Bad Request: chat not found")
		}
		return
	}
	t.nextMsg[s.ChatID]++
	s.MessageID = t.nextMsg[s.ChatID]
	t.sent = append(t.sent, s)
	t.mu.Unlock()
	writeResult(w, map[string]any{
		"message_id": s.MessageID,
		"date":       time.Now().Unix(),
		"chat":       map[string]any{"id": s.ChatID, "type": "private"},
		"text":       s.Text,
	})
}

// Edits returns the edits the fake accepted, oldest first.
func (t *Telegram) Edits() []Edit {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Edit(nil), t.edits...)
}

// Deleted reports whether the bot deleted a message of a chat.
func (t *Telegram) Deleted(chatID, messageID int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.deleted[strconv.FormatInt(chatID, 10)+":"+strconv.FormatInt(messageID, 10)]
}

// RefuseChanges makes editMessageText and deleteMessage fail as Telegram does for a message
// that can no longer be changed.
func (t *Telegram) RefuseChanges(refuse bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.refuseChange = refuse
}

// sentText is the text the bot last gave a message it sent, and whether the fake knows it.
func (t *Telegram) sentText(chat, msg int64) (string, bool) {
	text, found := "", false
	for _, s := range t.sent {
		if s.ChatID == chat && s.MessageID == msg {
			text, found = s.Text, true
		}
	}
	for _, e := range t.edits {
		if e.ChatID == chat && e.MessageID == msg {
			text = e.Text
		}
	}
	return text, found
}

func (t *Telegram) edit(w http.ResponseWriter, body map[string]json.RawMessage) {
	var e Edit
	if json.Unmarshal(body["chat_id"], &e.ChatID) != nil || json.Unmarshal(body["message_id"], &e.MessageID) != nil ||
		json.Unmarshal(body["text"], &e.Text) != nil || e.Text == "" {
		writeError(w, http.StatusBadRequest, "Bad Request: message text is empty")
		return
	}
	_ = json.Unmarshal(body["parse_mode"], &e.ParseMode)
	t.mu.Lock()
	defer t.mu.Unlock()
	key := strconv.FormatInt(e.ChatID, 10) + ":" + strconv.FormatInt(e.MessageID, 10)
	current, found := t.sentText(e.ChatID, e.MessageID)
	switch {
	case t.refuseChange:
		writeError(w, http.StatusBadRequest, "Bad Request: message can't be edited")
	case !found || t.deleted[key]:
		writeError(w, http.StatusBadRequest, "Bad Request: message to edit not found")
	case current == e.Text:
		writeError(w, http.StatusBadRequest, "Bad Request: message is not modified: specified new message content and reply markup are exactly the same as a current content and reply markup of the message")
	default:
		t.edits = append(t.edits, e)
		writeResult(w, map[string]any{"message_id": e.MessageID, "chat": map[string]any{"id": e.ChatID, "type": "private"}, "text": e.Text})
	}
}

func (t *Telegram) remove(w http.ResponseWriter, body map[string]json.RawMessage) {
	var chat, msg int64
	if json.Unmarshal(body["chat_id"], &chat) != nil || json.Unmarshal(body["message_id"], &msg) != nil {
		writeError(w, http.StatusBadRequest, "Bad Request: invalid message")
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	key := strconv.FormatInt(chat, 10) + ":" + strconv.FormatInt(msg, 10)
	_, found := t.sentText(chat, msg)
	switch {
	case t.refuseChange:
		writeError(w, http.StatusBadRequest, "Bad Request: message can't be deleted")
	case !found || t.deleted[key]:
		writeError(w, http.StatusBadRequest, "Bad Request: message to delete not found")
	default:
		if t.deleted == nil {
			t.deleted = map[string]bool{}
		}
		t.deleted[key] = true
		writeResult(w, true)
	}
}

// EditedUpdate builds the update of a user's new text for one of its private messages.
func (t *Telegram) EditedUpdate(from From, messageID int64, text string, sentAt, editedAt time.Time) []byte {
	t.mu.Lock()
	t.nextUpd++
	upd := t.nextUpd
	t.mu.Unlock()
	b, _ := json.Marshal(map[string]any{"update_id": upd, "edited_message": map[string]any{
		"message_id": messageID,
		"from":       map[string]any{"id": from.ID, "is_bot": false, "first_name": from.FirstName},
		"chat":       map[string]any{"id": from.ID, "type": "private", "first_name": from.FirstName},
		"date":       sentAt.Unix(),
		"edit_date":  editedAt.Unix(),
		"text":       text,
	}})
	return b
}

// Reaction returns the bot's reaction to a message of a chat ("" if none).
func (t *Telegram) Reaction(chatID, messageID int64) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.reactions[strconv.FormatInt(chatID, 10)+":"+strconv.FormatInt(messageID, 10)]
}

// RefuseReactions makes setMessageReaction fail as Telegram does for an emoji it does not take.
func (t *Telegram) RefuseReactions(refuse bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.refuseReaction = refuse
}

func (t *Telegram) setReaction(w http.ResponseWriter, body map[string]json.RawMessage) {
	var chat, msg int64
	var reaction []struct {
		Type  string `json:"type"`
		Emoji string `json:"emoji"`
	}
	if json.Unmarshal(body["chat_id"], &chat) != nil || json.Unmarshal(body["message_id"], &msg) != nil ||
		json.Unmarshal(body["reaction"], &reaction) != nil || len(reaction) > 1 {
		writeError(w, http.StatusBadRequest, "Bad Request: invalid reaction")
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.refuseReaction {
		writeError(w, http.StatusBadRequest, "Bad Request: REACTION_INVALID")
		return
	}
	if t.reactions == nil {
		t.reactions = map[string]string{}
	}
	key := strconv.FormatInt(chat, 10) + ":" + strconv.FormatInt(msg, 10)
	if len(reaction) == 0 {
		delete(t.reactions, key)
	} else {
		t.reactions[key] = reaction[0].Emoji
	}
	writeResult(w, true)
}

// ReactionUpdate builds the update of a user's new reaction (emoji "" removes it) to a
// message of its private chat with a bot.
func (t *Telegram) ReactionUpdate(from From, messageID int64, emoji string, at time.Time) []byte {
	t.mu.Lock()
	t.nextUpd++
	upd := t.nextUpd
	t.mu.Unlock()
	reaction := []map[string]any{}
	if emoji != "" {
		reaction = append(reaction, map[string]any{"type": "emoji", "emoji": emoji})
	}
	b, _ := json.Marshal(map[string]any{"update_id": upd, "message_reaction": map[string]any{
		"chat":         map[string]any{"id": from.ID, "type": "private", "first_name": from.FirstName},
		"message_id":   messageID,
		"user":         map[string]any{"id": from.ID, "is_bot": false, "first_name": from.FirstName},
		"date":         at.Unix(),
		"old_reaction": []any{},
		"new_reaction": reaction,
	}})
	return b
}

// Message builds the update of a private message from the user to a bot, with a fresh
// update_id and the next message id of the chat. extra adds fields to the message (photo,
// document…) and may be nil.
func (t *Telegram) Message(from From, text string, extra map[string]any) []byte {
	t.mu.Lock()
	t.nextUpd++
	upd := t.nextUpd
	t.nextMsg[from.ID]++
	id := t.nextMsg[from.ID]
	t.mu.Unlock()
	return Update(upd, from, id, text, time.Now(), extra)
}

// Update builds a private-chat message update.
func Update(updateID int64, from From, messageID int64, text string, at time.Time, extra map[string]any) []byte {
	user := map[string]any{"id": from.ID, "is_bot": false, "first_name": from.FirstName}
	if from.LastName != "" {
		user["last_name"] = from.LastName
	}
	if from.Username != "" {
		user["username"] = from.Username
	}
	msg := map[string]any{
		"message_id": messageID,
		"from":       user,
		"chat":       map[string]any{"id": from.ID, "type": "private", "first_name": from.FirstName},
		"date":       at.Unix(),
	}
	if text != "" {
		msg["text"] = text
	}
	for k, v := range extra {
		msg[k] = v
	}
	b, _ := json.Marshal(map[string]any{"update_id": updateID, "message": msg})
	return b
}

// Deliver posts an update to the webhook a bot registered, with its secret, and returns
// the status omni answered.
func (t *Telegram) Deliver(ctx context.Context, client *http.Client, botID int64, update []byte) (int, error) {
	h, ok := t.Webhook(botID)
	if !ok {
		return 0, errNoWebhook
	}
	return Post(ctx, client, h.URL, h.Secret, update)
}

// Post sends an update to url with the secret header.
func Post(ctx context.Context, client *http.Client, url, secret string, update []byte) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(update))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set(HeaderSecret, secret)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

type fakeError string

func (e fakeError) Error() string { return string(e) }

const errNoWebhook = fakeError("telegramtest: the bot has no webhook")

func writeResult(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": v})
}

func writeError(w http.ResponseWriter, status int, description string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	body := map[string]any{"ok": false, "error_code": status, "description": description}
	if status == http.StatusTooManyRequests {
		body["parameters"] = map[string]any{"retry_after": 1}
	}
	_ = json.NewEncoder(w).Encode(body)
}

// Token builds a bot token in BotFather's format for id.
func Token(id int64, secret string) string {
	return strconv.FormatInt(id, 10) + ":" + secret
}
