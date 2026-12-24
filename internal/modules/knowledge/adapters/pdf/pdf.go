// Package pdf takes the text of a PDF file for the knowledge base (ADR-0049) with
// github.com/ledongthuc/pdf. A PDF that a person uploads is untrusted: the reader is bounded by
// size, pages, characters and time, and a panic of the library counts as an unreadable file.
package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	lpdf "github.com/ledongthuc/pdf"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/app"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
)

// Timeout bounds the reading of one file.
const Timeout = 20 * time.Second

// Reader takes the text of PDF files.
type Reader struct {
	// Timeout overrides the default (tests).
	Timeout time.Duration
}

var _ app.PDFReader = Reader{}

// Text reads r, at most domain.MaxPDFBytes, and returns its text page by page. failure is set,
// with a nil error, when the file is not a readable PDF with text.
func (rd Reader) Text(ctx context.Context, r io.Reader) (app.PDFText, string, error) {
	data, err := io.ReadAll(io.LimitReader(r, domain.MaxPDFBytes+1))
	if err != nil {
		return app.PDFText{}, "", fmt.Errorf("knowledge: read pdf: %w", err)
	}
	if len(data) > domain.MaxPDFBytes {
		return app.PDFText{}, domain.PDFTooLarge, nil
	}
	if !bytes.HasPrefix(bytes.TrimLeft(data, "\x00\t\r\n "), []byte("%PDF-")) {
		return app.PDFText{}, domain.PDFNotPDF, nil
	}
	timeout := rd.Timeout
	if timeout <= 0 {
		timeout = Timeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	type result struct {
		text    app.PDFText
		failure string
	}
	done := make(chan result, 1)
	go func() {
		t, f := extract(ctx, data)
		done <- result{t, f}
	}()
	select {
	case res := <-done:
		return res.text, res.failure, nil
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return app.PDFText{}, domain.PDFUnreadable, nil
		}
		return app.PDFText{}, "", ctx.Err()
	}
}

// extract reads the pages of data; it stops when ctx ends (the goroutine of a file that never
// ends stops at the next page).
func extract(ctx context.Context, data []byte) (out app.PDFText, failure string) {
	defer func() {
		if recover() != nil {
			out, failure = app.PDFText{}, domain.PDFUnreadable
		}
	}()
	r, err := lpdf.NewReader(bytes.NewReader(data), int64(len(data)))
	switch {
	case errors.Is(err, lpdf.ErrInvalidPassword):
		return app.PDFText{}, domain.PDFEncrypted
	case err != nil:
		return app.PDFText{}, domain.PDFUnreadable
	}
	n := r.NumPage()
	if n == 0 {
		return app.PDFText{}, domain.PDFNoText
	}
	if n > domain.MaxPDFPages {
		return app.PDFText{}, domain.PDFTooManyPages
	}
	var b strings.Builder
	chars := 0
	for i := 1; i <= n; i++ {
		if ctx.Err() != nil {
			return app.PDFText{}, domain.PDFUnreadable
		}
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		text, err := p.GetPlainText(nil)
		if err != nil {
			continue // one bad page does not lose the others
		}
		text = Clean(text)
		if text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(text)
		chars += utf8.RuneCountInString(text) + 2
		if chars > domain.MaxBody {
			return app.PDFText{}, domain.PDFTooLong
		}
	}
	if strings.TrimSpace(b.String()) == "" {
		return app.PDFText{}, domain.PDFNoText
	}
	return app.PDFText{Text: b.String(), Pages: n}, ""
}

// Clean keeps the words of a page's text: invalid bytes and control characters out, spaces and
// blank lines folded, lines kept.
func Clean(s string) string {
	s = strings.ToValidUTF8(s, "")
	var lines []string
	blank := false
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
			if r == '\t' || r == '\r' || r == 0xa0 {
				return ' '
			}
			if r < 0x20 || r == 0x7f || r == utf8.RuneError {
				return -1
			}
			return r
		}, line)), " ")
		if line == "" {
			if len(lines) > 0 && !blank {
				lines = append(lines, "")
			}
			blank = true
			continue
		}
		blank = false
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
