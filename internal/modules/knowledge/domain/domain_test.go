package domain

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
)

func TestChunks_ShortSourceIsOneChunkWithItsTitle(t *testing.T) {
	got := Chunks("Envíos", "Enviamos en 48 horas.\n\nEl envío es gratis desde $50.")
	if len(got) != 1 {
		t.Fatalf("chunks = %d, want 1: %q", len(got), got)
	}
	if !strings.HasPrefix(got[0], "Envíos\n\n") || !strings.Contains(got[0], "gratis") {
		t.Fatalf("chunk = %q", got[0])
	}
}

func TestChunks_LongSourceIsCutWithOverlapAndTitle(t *testing.T) {
	var b strings.Builder
	for i := range 40 {
		b.WriteString("Esta es la frase número ")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteString(" del artículo largo sobre devoluciones. ")
		if i%5 == 4 {
			b.WriteString("\n\n")
		}
	}
	got := Chunks("Devoluciones", b.String())
	if len(got) < 2 {
		t.Fatalf("chunks = %d, want several", len(got))
	}
	for i, c := range got {
		if !strings.HasPrefix(c, "Devoluciones\n") {
			t.Errorf("chunk %d does not start with the title: %q", i, c[:30])
		}
		if n := utf8.RuneCountInString(c); n > MaxChunkLen {
			t.Errorf("chunk %d has %d characters", i, n)
		}
		if i > 0 && !strings.Contains(c, "\n…") {
			t.Errorf("chunk %d repeats nothing of the one before", i)
		}
	}
}

func TestChunks_ParagraphWithoutSpacesIsCut(t *testing.T) {
	got := Chunks("T", strings.Repeat("a", ChunkSize*3))
	if len(got) != 3 {
		t.Fatalf("chunks = %d, want 3", len(got))
	}
}

func TestChunks_EmptyBodyKeepsTheTitle(t *testing.T) {
	if got := Chunks("  ", " \n\n "); got != nil {
		t.Fatalf("chunks = %q, want none", got)
	}
	if got := Chunks("¿Hacen factura?", ""); len(got) != 1 || got[0] != "¿Hacen factura?" {
		t.Fatalf("chunks = %q", got)
	}
}

func match(id, source uuid.UUID) Match { return Match{ChunkID: id, SourceID: source} }

func TestMix_BothListsRankFirstAndOneSourceDoesNotFillTheList(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	c1, c2, c3, c4, c5 := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	semantic := []Match{match(c1, a), match(c2, a), match(c3, a), match(c4, b)}
	text := []Match{match(c4, b), match(c5, c), match(c1, a)}
	got := Mix(semantic, text, 10, 2)
	if len(got) != 4 {
		t.Fatalf("matches = %d, want 4 (two of source a)", len(got))
	}
	if got[0].ChunkID != c1 && got[0].ChunkID != c4 {
		t.Fatalf("first = %v, want one found both ways", got[0].ChunkID)
	}
	if got[0].By != ByBoth {
		t.Fatalf("first by = %q, want both", got[0].By)
	}
	per := map[uuid.UUID]int{}
	for _, m := range got {
		per[m.SourceID]++
		if m.ChunkID == c5 && m.By != ByText {
			t.Errorf("c5 by = %q, want text", m.By)
		}
	}
	if per[a] != 2 {
		t.Fatalf("source a has %d matches, want 2", per[a])
	}
	if got := Mix(semantic, text, 1, 3); len(got) != 1 {
		t.Fatalf("limit 1 gave %d", len(got))
	}
}

func TestContext_KeepsWithinTheBudget(t *testing.T) {
	var ms []Match
	for range 8 {
		ms = append(ms, Match{ChunkID: uuid.New(), Content: strings.Repeat("a", 1000)})
	}
	if got := Context(ms); len(got) != ContextChunks {
		t.Fatalf("context = %d, want %d", len(got), ContextChunks)
	}
	ms[0].Content = strings.Repeat("b", ContextChars+1)
	got := Context(ms)
	if len(got) == 0 || got[0].ChunkID == ms[0].ChunkID {
		t.Fatalf("a piece over the budget was kept")
	}
}

func TestTSQuery(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Hola, ¿cuánto tarda el envío a Córdoba?", "cuánto:* | tarda:* | envío:* | córdoba:*"},
		{"y o a el", ""},
		{"precio precio PRECIO", "precio:*"},
		{"x'); DROP TABLE x;--", "drop:* | table:*"},
		{"tel 123", "tel | 123"},
	} {
		if got := TSQuery(c.in); got != c.want {
			t.Errorf("TSQuery(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	long := strings.Repeat("palabra ", 3) + strings.Join(strings.Fields("uno1 dos2 tres3 cuatro4 cinco5 seis6 siete7 ocho8 nueve9 diez10 once11 doce12 trece13 catorce14 quince15 dieciseis16 diecisiete17"), " ")
	if n := len(strings.Split(TSQuery(long), " | ")); n != MaxQueryWords {
		t.Fatalf("words = %d, want %d", n, MaxQueryWords)
	}
}

func TestFields_Normalize(t *testing.T) {
	f, err := Fields{Kind: KindArticle, Title: "  Envíos ", Body: "Texto\n\n", Publish: true}.Normalize()
	if err != nil || f.Title != "Envíos" || f.Body != "Texto" || f.Initial() != StatusPublished {
		t.Fatalf("normalize = %+v, %v", f, err)
	}
	if f, _ := (Fields{Kind: KindFAQ, Title: "¿Q?", Body: "R"}).Normalize(); f.Initial() != StatusDraft {
		t.Fatalf("a FAQ not published is %q", f.Initial())
	}
	for _, c := range []struct {
		f     Fields
		field string
		code  string
	}{
		{Fields{Kind: KindArticle, Body: "x"}, "title", "required"},
		{Fields{Kind: KindArticle, Title: "a\x00b", Body: "x"}, "title", "invalid"},
		{Fields{Kind: KindFAQ, Title: "q", Body: "  "}, "body", "required"},
		{Fields{Kind: KindArticle, Title: "t", Body: strings.Repeat("a", MaxBody+1)}, "body", "too_long"},
		{Fields{Kind: KindPage}, "url", "required"},
		{Fields{Kind: KindPage, URL: "ftp://example.com/a"}, "url", "invalid"},
		{Fields{Kind: KindPage, URL: "https://user:pw@example.com/"}, "url", "invalid"},
		{Fields{Kind: "video"}, "kind", "invalid"},
	} {
		_, err := c.f.Normalize()
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Fields[0].Field != c.field || ve.Fields[0].Code != c.code {
			t.Errorf("%+v: err = %v, want %s %s", c.f.Kind, err, c.field, c.code)
		}
	}
	p, err := Fields{Kind: KindPage, URL: " https://Example.COM/envios#costos "}.Normalize()
	if err != nil || p.URL != "https://example.com/envios" || p.Initial() != StatusFetching {
		t.Fatalf("page = %+v, %v", p, err)
	}
}

func TestHash(t *testing.T) {
	if Hash("a") == Hash("b") || len(Hash("a")) != 64 {
		t.Fatal("hash")
	}
}

func TestPDFFields(t *testing.T) {
	f, err := Fields{Kind: KindPDF, FileName: " lista_de-precios 2027.PDF ", Body: " texto ", Publish: true}.Normalize()
	if err != nil || f.Title != "lista de precios 2027" || f.Body != "texto" || f.Initial() != StatusPublished {
		t.Fatalf("pdf fields = %+v, %v", f, err)
	}
	f, err = Fields{Kind: KindPDF, FileName: "a.pdf", Title: "Manual", Body: "x"}.Normalize()
	if err != nil || f.Title != "Manual" || f.Initial() != StatusDraft {
		t.Fatalf("pdf with a title = %+v, %v", f, err)
	}
	var ve *ValidationError
	if _, err = (Fields{Kind: KindPDF, FileName: "a.pdf"}).Normalize(); !errors.As(err, &ve) || ve.Fields[0] != (FieldError{"file", PDFNoText}) {
		t.Fatalf("pdf without text: %v", err)
	}
	if _, err = (Fields{Kind: KindPDF, Body: "x"}).Normalize(); !errors.As(err, &ve) || ve.Fields[0].Field != "file" {
		t.Fatalf("pdf without a file name: %v", err)
	}
	if !KindPDF.Valid() || KindPage.Written() {
		t.Fatal("kinds")
	}
}
