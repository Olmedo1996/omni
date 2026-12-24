package pdf_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/pdf"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/pdf/pdftest"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
)

func read(t *testing.T, data []byte) (string, int, string) {
	t.Helper()
	got, failure, err := pdf.Reader{}.Text(context.Background(), bytes.NewReader(data))
	require.NoError(t, err)
	return got.Text, got.Pages, failure
}

func TestText_TakesEveryPage(t *testing.T) {
	text, pages, failure := read(t, pdftest.Build("Enviamos a todo el pais en 48 horas.\nGratis desde 50 dolares.", "", "Garantia de 12 meses."))
	require.Empty(t, failure)
	require.Equal(t, 3, pages)
	require.Equal(t, "Enviamos a todo el pais en 48 horas.\nGratis desde 50 dolares.\n\nGarantia de 12 meses.", text)
}

func TestText_SaysWhyAFileHasNoText(t *testing.T) {
	_, _, failure := read(t, pdftest.Build("", ""))
	require.Equal(t, domain.PDFNoText, failure, "a scan without text")
	_, _, failure = read(t, []byte("hola, no soy un PDF"))
	require.Equal(t, domain.PDFNotPDF, failure)
	_, _, failure = read(t, []byte("%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\n%%EOF"))
	require.Equal(t, domain.PDFUnreadable, failure, "a broken file")
	broken := pdftest.Build("texto")
	_, _, failure = read(t, broken[:len(broken)/2])
	require.Equal(t, domain.PDFUnreadable, failure, "a cut file")
	_, _, failure = read(t, append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("x"), domain.MaxPDFBytes)...))
	require.Equal(t, domain.PDFTooLarge, failure)
}

func TestText_BoundsPagesAndCharacters(t *testing.T) {
	many := make([]string, domain.MaxPDFPages+1)
	for i := range many {
		many[i] = "p"
	}
	_, _, failure := read(t, pdftest.Build(many...))
	require.Equal(t, domain.PDFTooManyPages, failure)

	line := strings.Repeat("palabra ", 100)
	long := make([]string, 140)
	for i := range long {
		long[i] = strings.Repeat(line+"\n", 9)
	}
	_, _, failure = read(t, pdftest.Build(long...))
	require.Equal(t, domain.PDFTooLong, failure)
}

func TestText_StopsAtTheTimeout(t *testing.T) {
	_, failure, err := pdf.Reader{Timeout: time.Nanosecond}.Text(context.Background(), bytes.NewReader(pdftest.Build("hola")))
	require.NoError(t, err)
	require.Contains(t, []string{"", domain.PDFUnreadable}, failure, "a timeout before the end is an unreadable file")
}

func TestClean(t *testing.T) {
	require.Equal(t, "uno dos\n\ntres", pdf.Clean("  uno\t dos \x01\n\n\n tres\u00a0 "))
}
