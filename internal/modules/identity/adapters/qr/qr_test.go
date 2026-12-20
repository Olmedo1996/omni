package qr

import (
	"strings"
	"testing"
)

func TestSVG_DrawsASquareCode(t *testing.T) {
	svg, err := SVG("otpauth://totp/omni:ana@example.com?secret=GEZDGNBVGY3TQOJQ&issuer=omni")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(svg, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 `) || !strings.Contains(svg, `<path d="M`) {
		t.Fatalf("unexpected svg %.120s", svg)
	}
	if strings.Contains(svg, "otpauth") || strings.Contains(svg, "GEZD") {
		t.Fatal("the svg carries the text of the code")
	}
}
