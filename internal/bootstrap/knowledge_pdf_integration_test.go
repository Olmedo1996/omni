//go:build integration

package bootstrap_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/pdf/pdftest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

func (a *aiEnv) pdf(c *testkit.Client, method, path, name string, data []byte, fields map[string]string) *httptest.ResponseRecorder {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	fw, _ := w.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = w.Close()
	return c.DoRaw(method, path, &b, w.FormDataContentType())
}

// TestKnowledge_PDFSources covers spec 0041 part 3: a PDF is read at once, its text becomes a
// source cut into pieces and found by the search and the AI; a file without text, broken or too
// large is refused with why; another file replaces the text at the version read; agents and
// other companies upload nothing.
func TestKnowledge_PDFSources(t *testing.T) {
	a := kbEnv(t)
	file := pdftest.Build("Politica de cambios\nPodes cambiar un producto dentro de los 15 dias.", "Los cambios son gratis con el ticket.")

	src := testkit.Decode[kbSource](t, a.pdf(a.admin, http.MethodPost, "/api/v1/knowledge/sources/pdf", "politica_de-cambios.pdf", file, nil), http.StatusCreated)
	require.Equal(t, "pdf", src.Kind)
	require.Equal(t, "politica de cambios", src.Title, "the title comes from the file name")
	require.Equal(t, "published", src.Status)
	require.Contains(t, src.Body, "15 dias")
	a.embedded(t, "pdf embedded", 1)
	found := a.search(t, a.ana, "cambiar+producto")
	require.NotEmpty(t, found)
	require.Equal(t, src.ID, found[0].SourceID)

	draft := testkit.Decode[kbSource](t, a.pdf(a.admin, http.MethodPost, "/api/v1/knowledge/sources/pdf", "garantia.pdf",
		pdftest.Build("Garantia extendida de 24 meses."), map[string]string{"title": "Garantía", "publish": "false"}), http.StatusCreated)
	require.Equal(t, "Garantía", draft.Title)
	require.Equal(t, "draft", draft.Status)

	// Why a file is refused.
	for name, c := range map[string]struct {
		data []byte
		code string
	}{
		"scan.pdf":    {pdftest.Build("", ""), "no_text"},
		"nota.pdf":    {[]byte("solo texto"), "not_pdf"},
		"cortado.pdf": {file[:len(file)/2], "unreadable"},
	} {
		rec := a.pdf(a.admin, http.MethodPost, "/api/v1/knowledge/sources/pdf", name, c.data, nil)
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, name)
		require.Contains(t, rec.Body.String(), `"code":"`+c.code+`"`, name)
	}
	big := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("x"), 11<<20)...)
	require.Equal(t, http.StatusRequestEntityTooLarge, a.pdf(a.admin, http.MethodPost, "/api/v1/knowledge/sources/pdf", "big.pdf", big, nil).Code)
	require.Equal(t, http.StatusBadRequest, a.admin.Do(http.MethodPost, "/api/v1/knowledge/sources/pdf", `{}`).Code)
	require.Equal(t, "validation_failed", testkit.Code(t, a.admin.Do(http.MethodPost, "/api/v1/knowledge/sources",
		`{"kind":"pdf","title":"x","body":"y"}`), http.StatusUnprocessableEntity), "a PDF is uploaded, never sent as JSON")

	// Another file replaces the text at the version read; the title and status stay.
	v := strconv.Itoa(src.Version)
	next := testkit.Decode[kbSource](t, a.pdf(a.admin, http.MethodPut, "/api/v1/knowledge/sources/"+src.ID+"/pdf", "cambios-2027.pdf",
		pdftest.Build("Podes cambiar un producto dentro de los 30 dias."), map[string]string{"version": v}), http.StatusOK)
	require.Equal(t, src.Version+1, next.Version)
	require.Equal(t, "politica de cambios", next.Title)
	require.Contains(t, next.Body, "30 dias")
	require.Equal(t, "version_conflict", testkit.Code(t, a.pdf(a.admin, http.MethodPut, "/api/v1/knowledge/sources/"+src.ID+"/pdf",
		"x.pdf", file, map[string]string{"version": v}), http.StatusConflict))
	waitFor(t, "replaced pieces", func() bool {
		return a.e.Count(`SELECT count(*) FROM knowledge_chunks WHERE source_id = $1 AND content LIKE '%30 dias%'`, src.ID) == 1 &&
			a.e.Count(`SELECT count(*) FROM knowledge_chunks WHERE source_id = $1`, src.ID) == 1
	})
	require.Equal(t, "validation_failed", testkit.Code(t, a.admin.Do(http.MethodPatch, "/api/v1/knowledge/sources/"+src.ID,
		`{"body":"otro","version":`+strconv.Itoa(next.Version)+`}`), http.StatusUnprocessableEntity), "the text of a PDF comes from its file")
	renamed := testkit.Decode[kbSource](t, a.admin.Do(http.MethodPatch, "/api/v1/knowledge/sources/"+src.ID,
		`{"title":"Cambios","version":`+strconv.Itoa(next.Version)+`}`), http.StatusOK)
	require.Equal(t, "Cambios", renamed.Title)
	require.Equal(t, "validation_failed", testkit.Code(t, a.pdf(a.admin, http.MethodPut, "/api/v1/knowledge/sources/"+draft.ID+"/pdf",
		"x.pdf", file, map[string]string{"version": "abc"}), http.StatusUnprocessableEntity))

	// Agents and other companies upload nothing.
	require.Equal(t, http.StatusForbidden, a.pdf(a.ana, http.MethodPost, "/api/v1/knowledge/sources/pdf", "a.pdf", file, nil).Code)
	require.Equal(t, http.StatusNotFound, a.pdf(a.other, http.MethodPut, "/api/v1/knowledge/sources/"+src.ID+"/pdf", "a.pdf", file,
		map[string]string{"version": strconv.Itoa(renamed.Version)}).Code)
	require.Empty(t, a.search(t, a.other, "cambiar+producto"))
}
