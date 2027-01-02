// Package domain holds the rules of attachments (spec 0029): which files Omni takes, how
// they are named and in which states they live. It knows no database, HTTP or S3.
package domain

import (
	"errors"
	"fmt"
	"mime"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Kind is the class of a file, as the inbox settings and the interface see it.
type Kind string

// Kinds of file (spec 0029 §5.3 and §5.14).
const (
	KindImage    Kind = "image"
	KindAudio    Kind = "audio"
	KindVideo    Kind = "video"
	KindDocument Kind = "document"
	KindArchive  Kind = "archive"
)

// Status is where an attachment stands.
type Status string

// States: an incoming file is pending until it is downloaded from its provider.
const (
	StatusPending Status = "pending"
	StatusReady   Status = "ready"
	StatusFailed  Status = "failed"
)

// Reasons an attachment failed.
const (
	ReasonTooLarge        = "too_large"
	ReasonTypeNotAllowed  = "type_not_allowed"
	ReasonUnavailable     = "unavailable"
	ReasonKindNotAccepted = "kind_not_accepted"
)

// Who uploaded a file.
const (
	ByUser     = "user"
	ByVisitor  = "visitor"
	ByProvider = "provider"
)

// Limits (spec 0029 §5).
const (
	// MaxPerMessage is how many files one message may carry (P4).
	MaxPerMessage = 10
	// MaxFilenameLen is the longest name kept, in characters.
	MaxFilenameLen = 255
	// UnsentFor is how long an upload waits to be sent before the sweep deletes it.
	UnsentFor = 24 * time.Hour
	// LinkFor is how long a presigned download link works.
	LinkFor = 5 * time.Minute
)

// Errors of the module.
var (
	ErrNotFound       = errors.New("attachments: not found")
	ErrTooLarge       = errors.New("attachments: file too large")
	ErrTypeNotAllowed = errors.New("attachments: type not allowed")
	// ErrKindNotAccepted: the inbox does not take this kind of file from customers.
	ErrKindNotAccepted = errors.New("attachments: kind not accepted by the inbox")
	// ErrNotAvailable: an upload to send does not exist, is someone else's or was sent.
	ErrNotAvailable = errors.New("attachments: attachment not available")
	ErrNotReady     = errors.New("attachments: attachment not ready")
	ErrTooMany      = errors.New("attachments: too many files")
	ErrEmpty        = errors.New("attachments: empty file")
	// ErrStorageUnavailable: S3 is not configured or does not answer.
	ErrStorageUnavailable = errors.New("attachments: storage unavailable")
	// ErrMediaGone: the provider says the file no longer exists or was never there.
	ErrMediaGone = errors.New("attachments: the provider has no such file")
	// ErrNoSharing: the server has no public address or no key, so it cannot share a file (spec 0074).
	ErrNoSharing = errors.New("attachments: files cannot be shared by link")
	// ErrJobTenantMismatch: a job's company differs from the company it runs for.
	ErrJobTenantMismatch = errors.New("attachments: job tenant mismatch")
)

// TooLargeError carries the limit a file went over.
type TooLargeError struct{ MaxBytes int64 }

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("attachments: file over %d bytes", e.MaxBytes)
}

// Unwrap makes errors.Is(err, ErrTooLarge) true.
func (e *TooLargeError) Unwrap() error { return ErrTooLarge }

// Attachment is one file of a conversation.
type Attachment struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	ConversationID *uuid.UUID
	VisitorID      *uuid.UUID
	MessageID      *uuid.UUID
	Position       *int
	UploadedByType string
	UploadedByID   *uuid.UUID
	Kind           Kind
	Filename       string
	ContentType    string
	SizeBytes      int64
	SHA256         []byte
	Status         Status
	FailureReason  *string
	// ProviderMediaRef is the provider's id of an incoming file (Meta media id, Telegram
	// file_id); ProviderMessageID is the provider's id once the file was sent.
	ProviderMediaRef  *string
	ProviderMessageID *string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// StorageKey is where the file lives in the bucket: fixed by its id, so writing it again
// overwrites the same object.
func StorageKey(tenant, id uuid.UUID) string { return "t/" + tenant.String() + "/a/" + id.String() }

// Key is StorageKey of a.
func (a Attachment) Key() string { return StorageKey(a.TenantID, a.ID) }

// Inline reports whether the browser may show the file in the page (images, audio and
// video); anything else is always downloaded (spec 0029 §5.9).
func (a Attachment) Inline() bool {
	return a.Kind == KindImage || a.Kind == KindAudio || a.Kind == KindVideo
}

// ContentDisposition is how the browser gets the file (spec 0029 §5.9): in the page for
// images, audio and video, as a download for anything else, with the name for both.
func (a Attachment) ContentDisposition() string {
	kind := "attachment"
	if a.Inline() {
		kind = "inline"
	}
	if a.Filename == "" {
		return kind
	}
	if v := mime.FormatMediaType(kind, map[string]string{"filename": a.Filename}); v != "" {
		return v
	}
	return kind + "; filename*=UTF-8''" + url.PathEscape(a.Filename)
}

// SanitizeFilename keeps the last element of a name, without control characters or
// separators, at most MaxFilenameLen characters. "" when nothing is left.
func SanitizeFilename(name string) string {
	name = strings.ToValidUTF8(name, "")
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(strings.TrimSpace(name))
	if name == "." || name == "/" || name == ".." {
		return ""
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '"' || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > MaxFilenameLen {
		ext := path.Ext(name)
		if utf8.RuneCountInString(ext) > 16 {
			ext = ""
		}
		keep := MaxFilenameLen - utf8.RuneCountInString(ext)
		name = string([]rune(name)[:keep]) + ext
	}
	return name
}
