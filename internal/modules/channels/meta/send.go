package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Olmedo1996/omni/internal/modules/channels"
)

// Errors of a send that never reached Meta.
var (
	ErrBadRecipient = errors.New("meta: invalid recipient")
	ErrBadText      = errors.New("meta: invalid text")
	ErrBadMedia     = errors.New("meta: invalid media")
)

const mb = 1 << 20

// MaxDownloadBytes is the largest file Meta delivers in a message (video, audio, file).
const MaxDownloadBytes = 25 * mb

// The kinds of attachment the Send API takes.
const (
	AttachImage = "image"
	AttachAudio = "audio"
	AttachVideo = "video"
	AttachFile  = "file"
)

// AttachmentType is how a file of this type goes to Messenger: images, audio and video in
// line, anything else as a file.
func AttachmentType(mimeType string) string {
	switch {
	case mimeType == "image/jpeg" || mimeType == "image/png" || mimeType == "image/gif":
		return AttachImage
	case strings.HasPrefix(mimeType, "audio/"):
		return AttachAudio
	case mimeType == "video/mp4" || mimeType == "video/quicktime" || mimeType == "video/webm":
		return AttachVideo
	}
	return AttachFile
}

// MessengerFileFits reports whether Messenger takes a file of this type and size: images
// up to 8 MB, the rest up to 25 MB.
func MessengerFileFits(mimeType string, size int64) bool {
	limit := int64(25 * mb)
	if AttachmentType(mimeType) == AttachImage {
		limit = 8 * mb
	}
	return size > 0 && size <= limit
}

// instagramTypes are the types Instagram takes by link (spec 0074): images up to 8 MB, audio,
// video and PDF up to 25 MB.
var instagramTypes = map[string]string{
	"image/jpeg": AttachImage, "image/png": AttachImage,
	"audio/aac": AttachAudio, "audio/mp4": AttachAudio, "audio/wav": AttachAudio,
	"video/mp4": AttachVideo, "video/ogg": AttachVideo, "video/quicktime": AttachVideo, "video/webm": AttachVideo,
	"application/pdf": AttachFile,
}

// InstagramFileFits reports whether Instagram takes a file of this type and size.
func InstagramFileFits(mimeType string, size int64) bool {
	kind, ok := instagramTypes[mimeType]
	if !ok {
		return false
	}
	limit := int64(25 * mb)
	if kind == AttachImage {
		limit = 8 * mb
	}
	return size > 0 && size <= limit
}

// Sender sends from one connected page or Instagram account.
type Sender struct {
	Client    *Client
	Channel   string
	AccountID string
	Token     string
	// Metadata goes with every message and comes back in its echo: omni sends
	// "omni:<message id>" so the echo is known as its own (spec 0051 §5.4).
	Metadata string
	// HumanAgent sends with Meta's HUMAN_AGENT tag: a person answers after the 24-hour
	// window (spec 0051 §5.2).
	HumanAgent bool
}

// tagging is the messaging type and tag of a send.
func (s Sender) tagging() (messagingType, tag string) {
	switch {
	case s.HumanAgent:
		return "MESSAGE_TAG", "HUMAN_AGENT"
	case s.Channel == Messenger:
		return "RESPONSE", ""
	}
	return "", ""
}

type sendResponse struct {
	RecipientID string `json:"recipient_id"`
	MessageID   string `json:"message_id"`
}

func (s Sender) path() (base, path string, err error) {
	if !numericID.MatchString(s.AccountID) {
		return "", "", ErrBadRecipient
	}
	if s.Channel == Instagram {
		return s.Client.InstagramURL, s.AccountID + "/messages", nil
	}
	return s.Client.FacebookURL, s.AccountID + "/messages", nil
}

func validRecipient(ref string) bool {
	return numericID.MatchString(ref)
}

func (s Sender) post(ctx context.Context, msg map[string]any) (_ string, err error) {
	base, path, err := s.path()
	if err != nil {
		return "", err
	}
	defer func(start time.Time) { observeSend(ctx, s.Channel, start, err) }(time.Now())
	var out sendResponse
	if err := s.Client.call(ctx, base, http.MethodPost, path, s.Token, nil, msg, &out); err != nil {
		return "", err
	}
	if out.MessageID == "" || len(out.MessageID) > channels.MaxIDLen {
		return "", &Error{Class: ClassUnknown, Status: http.StatusOK}
	}
	return out.MessageID, nil
}

func (s Sender) message(to string, message map[string]any) map[string]any {
	if s.Metadata != "" {
		message["metadata"] = s.Metadata
	}
	m := map[string]any{"recipient": map[string]any{"id": to}, "message": message}
	if kind, tag := s.tagging(); kind != "" {
		m["messaging_type"] = kind
		if tag != "" {
			m["tag"] = tag
		}
	}
	return m
}

// TextFits reports whether text can go as one message of the channel.
func TextFits(channel, text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	if channel == Instagram {
		return len(text) <= MaxInstagramText
	}
	return utf8.RuneCountInString(text) <= MaxMessengerText
}

// SendText sends a text message and returns Meta's message id. Errors are *Error (see
// Class) or one of the errors above.
func (s Sender) SendText(ctx context.Context, to, text string) (string, error) {
	if !validRecipient(to) {
		return "", ErrBadRecipient
	}
	if !TextFits(s.Channel, text) {
		return "", ErrBadText
	}
	return s.post(ctx, s.message(to, map[string]any{"text": text}))
}

// ErrBadReaction says Instagram takes no such reaction: only a heart (spec 0051 §5.5).
var ErrBadReaction = errors.New("meta: instagram takes only a heart as a reaction")

// heart is the one reaction Instagram's Send API takes ("love").
var heart = map[string]bool{"\u2764": true, "\u2764\ufe0f": true}

// SendReaction puts (emoji a heart) or removes (emoji "") the account's reaction to the
// contact's message on Instagram (sender_action react or unreact).
func (s Sender) SendReaction(ctx context.Context, to, mid, emoji string) error {
	if !validRecipient(to) {
		return ErrBadRecipient
	}
	if s.Channel != Instagram || mid == "" || (emoji != "" && !heart[emoji]) {
		return ErrBadReaction
	}
	body := map[string]any{"recipient": map[string]any{"id": to}, "sender_action": "unreact",
		"payload": map[string]any{"message_id": mid}}
	if emoji != "" {
		body["sender_action"] = "react"
		body["payload"] = map[string]any{"message_id": mid, "reaction": "love"}
	}
	base, path, err := s.path()
	if err != nil {
		return err
	}
	return s.Client.call(ctx, base, http.MethodPost, path, s.Token, nil, body, nil)
}

// SendFile sends a file and returns Meta's message id: to Messenger in the same request
// (multipart upload), to Instagram by the shared link in f.URL, which Meta downloads while the
// request runs (spec 0074).
func (s Sender) SendFile(ctx context.Context, to string, f channels.OutboundFile) (_ string, err error) {
	if !validRecipient(to) {
		return "", ErrBadRecipient
	}
	if s.Channel == Instagram {
		return s.sendLink(ctx, to, f)
	}
	if s.Channel != Messenger || f.Body == nil || !MessengerFileFits(f.MimeType, f.Size) {
		return "", ErrBadMedia
	}
	base, path, err := s.path()
	if err != nil {
		return "", err
	}
	defer func(start time.Time) { observeSend(ctx, s.Channel, start, err) }(time.Now())
	recipient, _ := json.Marshal(map[string]any{"id": to})
	body := map[string]any{"attachment": map[string]any{
		"type": AttachmentType(f.MimeType), "payload": map[string]any{"is_reusable": false}}}
	if s.Metadata != "" {
		body["metadata"] = s.Metadata
	}
	message, _ := json.Marshal(body)
	pr, pw := io.Pipe()
	form := multipart.NewWriter(pw)
	go func() {
		kind, tag := s.tagging()
		err := writeFile(form, map[string]string{"recipient": string(recipient), "message": string(message),
			"messaging_type": kind, "tag": tag}, f)
		if err == nil {
			err = form.Close()
		}
		_ = pw.CloseWithError(err)
	}()
	var out sendResponse
	err = s.Client.send(ctx, s.Client.Files, base, http.MethodPost, path, s.Token, nil, form.FormDataContentType(), pr, &out)
	_ = pr.Close()
	if err != nil {
		return "", err
	}
	if out.MessageID == "" || len(out.MessageID) > channels.MaxIDLen {
		return "", &Error{Class: ClassUnknown, Status: http.StatusOK}
	}
	return out.MessageID, nil
}

func (s Sender) sendLink(ctx context.Context, to string, f channels.OutboundFile) (_ string, err error) {
	if !strings.HasPrefix(f.URL, "https://") && !strings.HasPrefix(f.URL, "http://") || !InstagramFileFits(f.MimeType, f.Size) {
		return "", ErrBadMedia
	}
	body := map[string]any{"attachment": map[string]any{
		"type": instagramTypes[f.MimeType], "payload": map[string]any{"url": f.URL}}}
	if s.Metadata != "" {
		body["metadata"] = s.Metadata
	}
	base, path, err := s.path()
	if err != nil {
		return "", err
	}
	defer func(start time.Time) { observeSend(ctx, s.Channel, start, err) }(time.Now())
	b, err := json.Marshal(s.message(to, body))
	if err != nil {
		return "", &Error{Class: ClassPermanent}
	}
	// Meta downloads the file while the request runs: the client of files, with its longer timeout.
	var out sendResponse
	if err = s.Client.send(ctx, s.Client.Files, base, http.MethodPost, path, s.Token, nil, "application/json", bytes.NewReader(b), &out); err != nil {
		return "", err
	}
	if out.MessageID == "" || len(out.MessageID) > channels.MaxIDLen {
		err = &Error{Class: ClassUnknown, Status: http.StatusOK}
		return "", err
	}
	return out.MessageID, nil
}

func writeFile(form *multipart.Writer, fields map[string]string, f channels.OutboundFile) error {
	for _, k := range []string{"recipient", "message", "messaging_type", "tag"} {
		if fields[k] == "" {
			continue
		}
		if err := form.WriteField(k, fields[k]); err != nil {
			return err
		}
	}
	name := f.Filename
	if name == "" {
		name = "file"
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "filedata", "filename": name}))
	h.Set("Content-Type", f.MimeType)
	part, err := form.CreatePart(h)
	if err != nil {
		return err
	}
	_, err = io.Copy(part, f.Body)
	return err
}

// Profile is what Meta shows of a contact.
type Profile struct {
	Name string
	// Username is the Instagram handle, without "@".
	Username string
}

// Profile reads the name of the contact with id ref (PSID or IGSID). A person who does not
// share it is a permanent *Error.
func (s Sender) Profile(ctx context.Context, ref string) (Profile, error) {
	if !validRecipient(ref) {
		return Profile{}, ErrBadRecipient
	}
	if s.Channel == Instagram {
		var out struct {
			Name     string `json:"name"`
			Username string `json:"username"`
		}
		if err := s.Client.call(ctx, s.Client.InstagramURL, http.MethodGet, ref, s.Token,
			url.Values{"fields": {"name,username"}}, nil, &out); err != nil {
			return Profile{}, err
		}
		return Profile{Name: clip(out.Name, 200), Username: clip(strings.TrimPrefix(out.Username, "@"), 64)}, nil
	}
	var out struct {
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	}
	if err := s.Client.call(ctx, s.Client.FacebookURL, http.MethodGet, ref, s.Token,
		url.Values{"fields": {"first_name,last_name"}}, nil, &out); err != nil {
		return Profile{}, err
	}
	return Profile{Name: clip(strings.TrimSpace(out.FirstName+" "+out.LastName), 200)}, nil
}

// Download reads a customer's file from the link Meta put in the webhook. Only Meta's
// content hosts over HTTPS are read (the link comes in a signed body, but omni never
// follows a link elsewhere), and the token is never sent: the link is signed by Meta.
func (c *Client) Download(ctx context.Context, link string, limit int64) (channels.Download, error) {
	if !c.mediaHost(link) {
		return channels.Download{}, channels.ErrMediaGone
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return channels.Download{}, channels.ErrMediaGone
	}
	resp, err := c.Files.Do(req)
	if err != nil {
		return channels.Download{}, &Error{Class: ClassRetry}
	}
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusForbidden:
		_ = resp.Body.Close()
		return channels.Download{}, channels.ErrMediaGone // the signed link expired
	case resp.StatusCode >= 300:
		_ = resp.Body.Close()
		return channels.Download{}, &Error{Class: classify(resp.StatusCode, 0), Status: resp.StatusCode}
	case limit > 0 && resp.ContentLength > limit:
		_ = resp.Body.Close()
		return channels.Download{}, &channels.MediaTooLargeError{MaxBytes: limit}
	}
	mt, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
	size := resp.ContentLength
	if size < 0 {
		size = 0
	}
	return channels.Download{Body: resp.Body, MimeType: clip(strings.ToLower(strings.TrimSpace(mt)), channels.MaxCodeLen), Size: size}, nil
}

// mediaHost reports whether a link may be read: Meta's content hosts over HTTPS, or any
// host when the client is pointed at the fake.
func (c *Client) mediaHost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return false
	}
	if c.AnyMediaHost {
		return true
	}
	if u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	for _, d := range []string{"fbsbx.com", "fbcdn.net", "cdninstagram.com", "facebook.com", "instagram.com"} {
		if h == d || strings.HasSuffix(h, "."+d) {
			return true
		}
	}
	return false
}

// do sends a prepared GET and decodes its JSON answer into out.
func (c *Client) do(req *http.Request, out any) error {
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return &Error{Class: ClassRetry}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return &Error{Class: ClassRetry, Status: resp.StatusCode}
	}
	if resp.StatusCode >= 300 {
		var ae apiError
		_ = json.Unmarshal(raw, &ae)
		return &Error{Class: classify(resp.StatusCode, ae.Error.Code), Status: resp.StatusCode, Code: ae.Error.Code, Subcode: ae.Error.Subcode}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &Error{Class: ClassRetry, Status: resp.StatusCode}
	}
	return nil
}

// QuickReply is one option of a message with options (spec 0062): Payload comes back when
// the contact taps it.
type QuickReply struct {
	Payload, Title string
}

// Limits of quick replies (Messenger and Instagram).
const (
	MaxQuickReplies      = 13
	MaxQuickReplyTitle   = 20
	MaxQuickReplyPayload = 1000
)

// ErrBadQuickReplies means the options do not fit quick replies.
var ErrBadQuickReplies = errors.New("meta: options do not fit quick replies")

// SendQuickReplies sends text with quick replies and returns Meta's message id.
func (s Sender) SendQuickReplies(ctx context.Context, to, text string, replies []QuickReply) (string, error) {
	if !validRecipient(to) {
		return "", ErrBadRecipient
	}
	if !TextFits(s.Channel, text) {
		return "", ErrBadText
	}
	if len(replies) == 0 || len(replies) > MaxQuickReplies {
		return "", ErrBadQuickReplies
	}
	qr := make([]map[string]any, len(replies))
	for i, r := range replies {
		if n := utf8.RuneCountInString(r.Title); n == 0 || n > MaxQuickReplyTitle || r.Payload == "" || len(r.Payload) > MaxQuickReplyPayload {
			return "", ErrBadQuickReplies
		}
		qr[i] = map[string]any{"content_type": "text", "title": r.Title, "payload": r.Payload}
	}
	return s.post(ctx, s.message(to, map[string]any{"text": text, "quick_replies": qr}))
}
