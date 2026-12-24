package bootstrap

import (
	"github.com/Olmedo1996/omni/internal/modules/conversations"
)

// converted returns r with its body written for one channel (spec 0039, ADR-0048): a body in
// Markdown goes through convert, plain text is left as it is.
func converted(r conversations.DeliveryRequest, convert func(string) string) conversations.DeliveryRequest {
	if r.Format == conversations.FormatMarkdown && r.Template == nil {
		r.Body = convert(r.Body)
	}
	return r
}
