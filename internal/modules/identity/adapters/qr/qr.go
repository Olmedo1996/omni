// Package qr draws the QR code of a two-step sign-in setup as SVG (spec 0036, ADR-0047). The
// server draws it so the browser loads no QR library and the secret never reaches a
// third-party service.
package qr

import (
	"fmt"
	"strings"

	"rsc.io/qr"
)

// quiet is the blank border, in modules, that readers need around the code.
const quiet = 4

// SVG returns text as a QR code with medium error correction: one path of black squares in
// a white square, scaled by the viewBox. The text is an otpauth:// link of omni, never
// input from someone else, and the SVG holds no text of it.
func SVG(text string) (string, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", fmt.Errorf("identity: qr: %w", err)
	}
	n := code.Size + 2*quiet
	var path strings.Builder
	for y := range code.Size {
		for x := range code.Size {
			if code.Black(x, y) {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`+
		`<rect width="%d" height="%d" fill="#fff"/><path d="%s" fill="#000"/></svg>`, n, n, n, n, path.String()), nil
}
