package whatsapp

import (
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Olmedo1996/omni/internal/modules/channels"
)

// fileTimeout bounds a whole download or upload of a file.
const fileTimeout = 4 * time.Minute

// The kinds of media message Meta takes (spec 0029 §5.2).
const (
	MediaImage    = "image"
	MediaAudio    = "audio"
	MediaVideo    = "video"
	MediaDocument = "document"
)

// MaxCaptionLen is Meta's limit for the caption of a media message, in characters.
const MaxCaptionLen = 1024

const mb = 1 << 20

// mediaID is a media id that is safe in a Graph path (Meta's are digits).
var mediaID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// ErrBadMedia is a file or media id that cannot be sent (wrong type, size or id).
var ErrBadMedia = errors.New("whatsapp: invalid media")

// MediaType is the kind of media message a file of this type goes as. Meta only plays some
// formats in line; anything else goes as a document, which takes every type.
func MediaType(mimeType string) string {
	switch mimeType {
	case "image/jpeg", "image/png":
		return MediaImage
	case "audio/aac", "audio/amr", "audio/mpeg", "audio/mp4", "audio/ogg":
		return MediaAudio
	case "video/mp4", "video/3gpp":
		return MediaVideo
	}
	return MediaDocument
}

// MaxMediaBytes is Meta's limit for a file sent as mediaType.
func MaxMediaBytes(mediaType string) int64 {
	switch mediaType {
	case MediaImage:
		return 5 * mb
	case MediaAudio, MediaVideo:
		return 16 * mb
	}
	return 100 * mb
}

// TakesCaption reports whether a media message of this kind carries a caption.
func TakesCaption(mediaType string) bool { return mediaType != MediaAudio }

// Fits reports whether a file of this type and size can be sent.
func Fits(mimeType string, size int64) bool {
	return size > 0 && size <= MaxMediaBytes(MediaType(mimeType))
}

type mediaInfo struct {
	URL      string `json:"url"`
	MimeType string `json:"mime_type"`
	FileSize int64  `json:"file_size"`
}

// Download reads the customer's file id with the token of the number. It refuses a
// file Meta declares over limit (MediaTooLargeError). A media id Meta does not know, or a
// file that is gone, is channels.ErrMediaGone; other failures are *Error.
func (c *Client) Download(ctx context.Context, token, id string, limit int64) (channels.Download, error) {
	if !mediaID.MatchString(id) || strings.Trim(id, ".") == "" {
		return channels.Download{}, channels.ErrMediaGone
	}
	var info mediaInfo
	if err := c.call(ctx, http.MethodGet, id, token, nil, nil, &info); err != nil {
		if e, ok := AsError(err); ok && e.Class == ClassPermanent {
			return channels.Download{}, channels.ErrMediaGone
		}
		return channels.Download{}, err
	}
	if limit > 0 && info.FileSize > limit {
		return channels.Download{}, &channels.MediaTooLargeError{MaxBytes: limit}
	}
	if !c.mediaHost(info.URL) {
		return channels.Download{}, &Error{Class: ClassPermanent}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.URL, nil)
	if err != nil {
		return channels.Download{}, &Error{Class: ClassPermanent}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.files().Do(req)
	if err != nil {
		return channels.Download{}, &Error{Class: ClassRetry}
	}
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		_ = resp.Body.Close()
		return channels.Download{}, channels.ErrMediaGone
	case resp.StatusCode >= 300:
		_ = resp.Body.Close()
		return channels.Download{}, &Error{Class: classify(resp.StatusCode, 0), Status: resp.StatusCode}
	case limit > 0 && resp.ContentLength > limit:
		_ = resp.Body.Close()
		return channels.Download{}, &channels.MediaTooLargeError{MaxBytes: limit}
	}
	size := info.FileSize
	if size <= 0 && resp.ContentLength > 0 {
		size = resp.ContentLength
	}
	return channels.Download{Body: resp.Body, MimeType: bareType(info.MimeType), Size: size}, nil
}

// mediaHost reports whether a media URL may get the token: Meta's own hosts over HTTPS, or
// the host of the configured Graph URL (the simulator).
func (c *Client) mediaHost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" {
		return false
	}
	if base, err := url.Parse(c.BaseURL); err == nil && base.Scheme == u.Scheme && base.Host == u.Host {
		return true
	}
	if u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	for _, d := range []string{"fbsbx.com", "facebook.com", "whatsapp.net", "fbcdn.net"} {
		if h == d || strings.HasSuffix(h, "."+d) {
			return true
		}
	}
	return false
}

func bareType(t string) string {
	t, _, _ = strings.Cut(t, ";")
	return clip(strings.ToLower(strings.TrimSpace(t)), channels.MaxCodeLen)
}

type uploadResponse struct {
	ID string `json:"id"`
}

// Upload sends a file to Meta for this number and returns its media id. Nothing reaches
// the customer yet, so every failure can be retried as a whole.
func (s Sender) Upload(ctx context.Context, f channels.OutboundFile) (string, error) {
	if !numericID.MatchString(s.PhoneNumberID) {
		return "", ErrBadRecipient
	}
	if f.Body == nil || !Fits(f.MimeType, f.Size) {
		return "", ErrBadMedia
	}
	pr, pw := io.Pipe()
	form := multipart.NewWriter(pw)
	go func() {
		err := writeUpload(form, f)
		if err == nil {
			err = form.Close()
		}
		_ = pw.CloseWithError(err)
	}()
	var out uploadResponse
	err := s.Graph.send(ctx, s.Graph.files(), http.MethodPost, s.PhoneNumberID+"/media", s.AccessToken, nil,
		form.FormDataContentType(), pr, &out)
	_ = pr.Close()
	if err != nil {
		if e, ok := AsError(err); ok && e.Class == ClassUnknown {
			e.Class = ClassRetry // an upload the customer never sees is safe to repeat
		}
		return "", err
	}
	if !mediaID.MatchString(out.ID) {
		return "", &Error{Class: ClassRetry, Status: http.StatusOK}
	}
	return out.ID, nil
}

func writeUpload(form *multipart.Writer, f channels.OutboundFile) error {
	for k, v := range map[string]string{"messaging_product": "whatsapp", "type": f.MimeType} {
		if err := form.WriteField(k, v); err != nil {
			return err
		}
	}
	h := textproto.MIMEHeader{}
	name := f.Filename
	if name == "" {
		name = "file"
	}
	h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": name}))
	h.Set("Content-Type", f.MimeType)
	part, err := form.CreatePart(h)
	if err != nil {
		return err
	}
	_, err = io.Copy(part, f.Body)
	return err
}

// MediaSend is an uploaded file to send as one message.
type MediaSend struct {
	MediaID   string
	MediaType string
	// Filename is shown on a document.
	Filename string
	// Caption is ignored for audio.
	Caption string
}

// SendMedia sends an uploaded file to the contact and returns Meta's message id.
func (s Sender) SendMedia(ctx context.Context, to string, m MediaSend) (string, error) {
	if !mediaID.MatchString(m.MediaID) {
		return "", ErrBadMedia
	}
	if utf8.RuneCountInString(m.Caption) > MaxCaptionLen {
		return "", ErrBadText
	}
	msg, err := s.base(to)
	if err != nil {
		return "", err
	}
	s.quote(msg)
	body := map[string]any{"id": m.MediaID}
	switch m.MediaType {
	case MediaImage, MediaVideo:
	case MediaAudio:
		m.Caption = ""
	case MediaDocument:
		if m.Filename != "" {
			body["filename"] = clip(m.Filename, 240)
		}
	default:
		return "", ErrBadMedia
	}
	if strings.TrimSpace(m.Caption) != "" {
		body["caption"] = m.Caption
	}
	msg["type"] = m.MediaType
	msg[m.MediaType] = body
	return s.post(ctx, msg)
}
