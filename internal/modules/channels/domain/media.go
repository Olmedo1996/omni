package domain

import (
	"errors"
	"fmt"
	"io"
)

// Download is a customer's file being read from a provider (spec 0029 §5.13). The caller
// closes Body.
type Download struct {
	Body io.ReadCloser
	// MimeType is what the provider declares, without parameters; it may be "".
	MimeType string
	// Size is what the provider declares, 0 when unknown.
	Size int64
}

// ErrMediaGone means the provider has no such file (expired, deleted or a wrong id): no
// retry helps.
var ErrMediaGone = errors.New("channels: the provider has no such file")

// MediaTooLargeError means the provider says the file is over MaxBytes, its own limit or
// the one asked for.
type MediaTooLargeError struct{ MaxBytes int64 }

func (e *MediaTooLargeError) Error() string {
	return fmt.Sprintf("channels: file over %d bytes", e.MaxBytes)
}

// OutboundFile is a file to send to a customer. Body is read once.
type OutboundFile struct {
	Body     io.Reader
	Filename string
	// MimeType is the detected type of the stored file.
	MimeType string
	Size     int64
}
