package app

import (
	"crypto/sha256"
	"io"
	"os"

	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
)

// spooled is a file copied to disk while it is checked, before it goes to S3. Close removes
// it.
type spooled struct {
	f    *os.File
	size int64
	sum  []byte
	head []byte
}

// headWriter keeps the first domain.SniffLen bytes written to it.
type headWriter struct{ b []byte }

func (h *headWriter) Write(p []byte) (int, error) {
	if room := domain.SniffLen - len(h.b); room > 0 {
		h.b = append(h.b, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// spool copies r to a temporary file, at most limit bytes: one more is a
// *domain.TooLargeError, none is domain.ErrEmpty. The file is ready to be read from the
// start.
func spool(r io.Reader, dir string, limit int64) (*spooled, error) {
	f, err := os.CreateTemp(dir, "omni-attachment-*")
	if err != nil {
		return nil, err
	}
	sp := &spooled{f: f}
	sum := sha256.New()
	head := &headWriter{}
	n, err := io.Copy(io.MultiWriter(f, sum, head), io.LimitReader(r, limit+1))
	if err == nil && n > limit {
		err = &domain.TooLargeError{MaxBytes: limit}
	}
	if err == nil && n == 0 {
		err = domain.ErrEmpty
	}
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		sp.Close()
		return nil, err
	}
	sp.size, sp.sum, sp.head = n, sum.Sum(nil), head.b
	return sp, nil
}

// Close removes the temporary file.
func (s *spooled) Close() {
	name := s.f.Name()
	_ = s.f.Close()
	_ = os.Remove(name)
}
