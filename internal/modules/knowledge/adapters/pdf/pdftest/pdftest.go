// Package pdftest builds small PDF files for tests: one page per text, in Helvetica.
package pdftest

import (
	"bytes"
	"fmt"
	"strings"
)

// Build returns a PDF with one page per text; a text "" makes a page without text (a scan).
// Texts use the characters of WinAnsi; ( ) and \ are escaped.
func Build(pages ...string) []byte {
	var b bytes.Buffer
	var offsets []int
	obj := func(s string) { offsets = append(offsets, b.Len()); b.WriteString(s) }
	b.WriteString("%PDF-1.4\n")
	kids := make([]string, len(pages))
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", 4+2*i)
	}
	obj("1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n")
	obj(fmt.Sprintf("2 0 obj<</Type/Pages/Kids[%s]/Count %d>>endobj\n", strings.Join(kids, " "), len(pages)))
	obj("3 0 obj<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>endobj\n")
	esc := strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`)
	for i, p := range pages {
		content := "q Q"
		if p != "" {
			var lines []string
			for j, l := range strings.Split(p, "\n") {
				lines = append(lines, fmt.Sprintf("BT /F1 12 Tf 72 %d Td (%s) Tj ET", 720-16*j, esc.Replace(l)))
			}
			content = strings.Join(lines, "\n")
		}
		obj(fmt.Sprintf("%d 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 612 792]/Resources<</Font<</F1 3 0 R>>>>/Contents %d 0 R>>endobj\n", 4+2*i, 5+2*i))
		obj(fmt.Sprintf("%d 0 obj<</Length %d>>stream\n%s\nendstream endobj\n", 5+2*i, len(content), content))
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, x)
	return b.Bytes()
}
