package app

import (
	"net/http"
	"strings"

	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
)

// Detect returns the type and kind of a file from its first bytes and its name (see
// domain.Detect), with the WHATWG sniffing of net/http.
func Detect(head []byte, filename string) (string, domain.Kind, error) {
	if len(head) > domain.SniffLen {
		head = head[:domain.SniffLen]
	}
	t := http.DetectContentType(head)
	if i := strings.IndexByte(t, ';'); i >= 0 {
		t = t[:i]
	}
	return domain.Detect(head, t, filename)
}
