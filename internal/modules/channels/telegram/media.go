package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Olmedo1996/omni/internal/modules/channels"
)

// fileTimeout bounds a whole download or upload of a file.
const fileTimeout = 4 * time.Minute

const mb = 1 << 20

// Telegram's limits for files (spec 0029 §5.2).
const (
	// MaxDownloadBytes is the most the Bot API hands out of a customer's file.
	MaxDownloadBytes = 20 * mb
	// MaxUploadBytes is the most a bot may send.
	MaxUploadBytes = 50 * mb
	// maxPhotoBytes is the most sendPhoto takes; a larger picture goes as a document.
	maxPhotoBytes = 10 * mb
	// MaxCaptionLen is the limit of a caption, in UTF-16 code units.
	MaxCaptionLen = 1024
)

// ErrBadMedia is a file that cannot be sent (no body, empty or over the limit).
var ErrBadMedia = errors.New("telegram: invalid media")

// fileID is a file_id that is safe in a request; Telegram's are URL-safe base64.
var fileID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,255}$`)

// Fits reports whether a file of this size can be sent.
func Fits(size int64) bool { return size > 0 && size <= MaxUploadBytes }

// sendMethod is the Bot API method and its file field for a file: the in-line players for
// the formats Telegram plays, a document for the rest.
func sendMethod(mimeType string, size int64) (method, field string) {
	switch {
	case (mimeType == "image/jpeg" || mimeType == "image/png" || mimeType == "image/webp") && size <= maxPhotoBytes:
		return "sendPhoto", "photo"
	case mimeType == "video/mp4":
		return "sendVideo", "video"
	case mimeType == "audio/mpeg" || mimeType == "audio/mp4":
		return "sendAudio", "audio"
	case mimeType == "audio/ogg":
		return "sendVoice", "voice"
	}
	return "sendDocument", "document"
}

type fileInfo struct {
	FileID   string `json:"file_id"`
	FileSize int64  `json:"file_size"`
	FilePath string `json:"file_path"`
}

// Download reads the customer's file with the bot's token. A file over limit or over the
// Bot API's 20 MB is a MediaTooLargeError; a file_id Telegram does not know is
// channels.ErrMediaGone; other failures are *Error.
func (c *Client) Download(ctx context.Context, token, id string, limit int64) (channels.Download, error) {
	if !fileID.MatchString(id) {
		return channels.Download{}, channels.ErrMediaGone
	}
	if limit <= 0 || limit > MaxDownloadBytes {
		limit = MaxDownloadBytes
	}
	var f fileInfo
	if err := c.call(ctx, token, "getFile", map[string]any{"file_id": id}, &f, false); err != nil {
		if e, ok := AsError(err); ok && e.Class == ClassPermanent {
			if e.Code == FailureTooBig {
				return channels.Download{}, &channels.MediaTooLargeError{MaxBytes: MaxDownloadBytes}
			}
			return channels.Download{}, channels.ErrMediaGone
		}
		return channels.Download{}, err
	}
	if f.FileSize > limit {
		return channels.Download{}, &channels.MediaTooLargeError{MaxBytes: limit}
	}
	if f.FilePath == "" || len(f.FilePath) > 1024 || strings.Contains(f.FilePath, "..") ||
		strings.ContainsAny(f.FilePath, "?#\\ \t\r\n") || strings.HasPrefix(f.FilePath, "/") {
		return channels.Download{}, channels.ErrMediaGone
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/file/bot"+token+"/"+f.FilePath, nil)
	if err != nil {
		return channels.Download{}, &Error{Class: ClassPermanent, Code: FailureBadRequest}
	}
	resp, err := c.files().Do(req) // err holds the URL, hence the token: dropped here
	if err != nil {
		return channels.Download{}, &Error{Class: ClassRetry}
	}
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		_ = resp.Body.Close()
		return channels.Download{}, channels.ErrMediaGone
	case resp.StatusCode >= 300:
		_ = resp.Body.Close()
		return channels.Download{}, classify(resp.StatusCode, envelope{})
	case resp.ContentLength > limit:
		_ = resp.Body.Close()
		return channels.Download{}, &channels.MediaTooLargeError{MaxBytes: limit}
	}
	size := f.FileSize
	if size <= 0 && resp.ContentLength > 0 {
		size = resp.ContentLength
	}
	return channels.Download{Body: resp.Body, Size: size}, nil
}

// SendFile sends one file to the contact's private chat, with caption on it, and returns
// the provider id of the message (MessageRef).
func (s Sender) SendFile(ctx context.Context, contactRef string, f channels.OutboundFile, caption string) (_ string, err error) {
	contactRef = strings.TrimSpace(contactRef)
	id, perr := strconv.ParseInt(contactRef, 10, 64)
	if !chatID.MatchString(contactRef) || perr != nil {
		return "", ErrBadRecipient
	}
	if f.Body == nil || !Fits(f.Size) {
		return "", ErrBadMedia
	}
	if !utf8.ValidString(caption) || len(utf16.Encode([]rune(caption))) > MaxCaptionLen {
		return "", ErrBadText
	}
	method, field := sendMethod(f.MimeType, f.Size)
	defer func(start time.Time) { observeSend(ctx, start, err) }(time.Now())
	pr, pw := io.Pipe()
	form := multipart.NewWriter(pw)
	go func() {
		err := writeFile(form, contactRef, field, caption, f)
		if err == nil && s.HTML && strings.TrimSpace(caption) != "" {
			err = form.WriteField("parse_mode", "HTML")
		}
		if r := s.replyTo(contactRef); err == nil && r != nil {
			var b []byte
			if b, err = json.Marshal(r); err == nil {
				err = form.WriteField("reply_parameters", string(b))
			}
		}
		if err == nil {
			err = form.Close()
		}
		_ = pw.CloseWithError(err)
	}()
	var out sentMessage
	err = s.API.send(ctx, s.API.files(), s.Token, method, form.FormDataContentType(), pr, &out, true)
	_ = pr.Close()
	if err != nil {
		return "", err
	}
	if out.MessageID <= 0 {
		return "", &Error{Class: ClassUnknown, Status: http.StatusOK}
	}
	chat := out.Chat.ID
	if chat == 0 {
		chat = id
	}
	return MessageRef(chat, out.MessageID), nil
}

func writeFile(form *multipart.Writer, chat, field, caption string, f channels.OutboundFile) error {
	if err := form.WriteField("chat_id", chat); err != nil {
		return err
	}
	if strings.TrimSpace(caption) != "" {
		if err := form.WriteField("caption", caption); err != nil {
			return err
		}
	}
	name := f.Filename
	if name == "" {
		name = "file"
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": field, "filename": name}))
	if f.MimeType != "" {
		h.Set("Content-Type", f.MimeType)
	}
	part, err := form.CreatePart(h)
	if err != nil {
		return err
	}
	_, err = io.Copy(part, f.Body)
	return err
}
