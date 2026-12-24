//go:build integration

package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/ai/aitest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type kbSource struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Title    string  `json:"title"`
	Body     string  `json:"body"`
	Status   string  `json:"status"`
	Failure  *string `json:"failure"`
	Version  int     `json:"version"`
	Chunks   int     `json:"chunks"`
	Embedded int     `json:"embedded"`
}

type kbList struct {
	Items    []kbSource `json:"items"`
	Semantic bool       `json:"semantic"`
}

type kbMatch struct {
	SourceID string `json:"source_id"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	By       string `json:"by"`
}

// kbEnv adds to the AI environment a chat model for replies and an embedding model.
func kbEnv(t *testing.T) *aiEnv {
	a := newAIEnv(t)
	p := testkit.Decode[aiProvider](t, a.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"openai_compatible","name":"Fake","base_url":"`+a.url+`/v1/","api_key":"`+aitest.Key+`"}`), http.StatusCreated)
	chat := testkit.Decode[aiModel](t, a.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-chat","purpose":"chat","input_price_per_mtok":0.4,"output_price_per_mtok":1.6}`), http.StatusCreated)
	emb := testkit.Decode[aiModel](t, a.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-embedding","purpose":"embedding","input_price_per_mtok":0.02}`), http.StatusCreated)
	a.settings(t, `{"enabled":true,"models":{"reply":"`+chat.ID+`","embedding":"`+emb.ID+`"},"monthly_budget_usd":null,"daily_calls_per_user":200,"version":0}`)
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(a.e.Logs.String())
		}
	})
	return a
}

func (a *aiEnv) source(t *testing.T, body string) kbSource {
	t.Helper()
	return testkit.Decode[kbSource](t, a.admin.Do(http.MethodPost, "/api/v1/knowledge/sources", body), http.StatusCreated)
}

func (a *aiEnv) embedded(t *testing.T, what string, n int) {
	t.Helper()
	waitFor(t, what, func() bool {
		return a.e.Count(`SELECT count(*) FROM knowledge_chunks WHERE tenant_id = $1 AND embedding IS NOT NULL`, a.tenant) == n &&
			a.e.Count(`SELECT count(*) FROM knowledge_chunks WHERE tenant_id = $1 AND embedding IS NULL`, a.tenant) == 0
	})
}

func (a *aiEnv) search(t *testing.T, c *testkit.Client, q string) []kbMatch {
	t.Helper()
	return testkit.Decode[struct{ Items []kbMatch }](t, c.Do(http.MethodGet, "/api/v1/knowledge/search?q="+q, ""), http.StatusOK).Items
}

// TestKnowledge_BaseSearchAndReplySources covers spec 0041 part 1 end to end with the fake
// provider: an admin writes articles and FAQs and adds a web page; the jobs cut them into
// pieces and embed them; agents find them by meaning and by their words but never drafts; a
// suggested reply reads what the base says about the customer's question and lists it; edits,
// unpublishing and deleting keep the pieces in step; another company sees nothing.
func TestKnowledge_BaseSearchAndReplySources(t *testing.T) {
	a := kbEnv(t)
	require.Equal(t, http.StatusForbidden, a.ana.Do(http.MethodPost, "/api/v1/knowledge/sources",
		`{"kind":"article","title":"x","body":"y","publish":true}`).Code, "agents do not write the base")

	ship := a.source(t, `{"kind":"article","title":"Envíos","body":"Enviamos a todo el país en 48 horas.\n\nEl envío es gratis desde 50 dólares.","publish":true}`)
	require.Equal(t, "published", ship.Status)
	late := a.source(t, `{"kind":"faq","title":"¿Qué hago si mi pedido no llegó?","body":"Si tu pedido no llegó en 48 horas, escribinos con el número de pedido y lo rastreamos.","publish":true}`)
	draft := a.source(t, `{"kind":"article","title":"Garantía","body":"Todos los productos tienen 12 meses de garantía.","publish":false}`)
	require.Equal(t, "draft", draft.Status)
	a.embedded(t, "two published sources embedded", 2)

	adminList := testkit.Decode[kbList](t, a.admin.Do(http.MethodGet, "/api/v1/knowledge/sources", ""), http.StatusOK)
	require.Len(t, adminList.Items, 3)
	require.True(t, adminList.Semantic)
	anaList := testkit.Decode[kbList](t, a.ana.Do(http.MethodGet, "/api/v1/knowledge/sources", ""), http.StatusOK)
	require.Len(t, anaList.Items, 2, "agents see only what is published")
	require.Equal(t, http.StatusNotFound, a.ana.Do(http.MethodGet, "/api/v1/knowledge/sources/"+draft.ID, "").Code)
	got := testkit.Decode[kbSource](t, a.ana.Do(http.MethodGet, "/api/v1/knowledge/sources/"+ship.ID, ""), http.StatusOK)
	require.Equal(t, 1, got.Chunks)
	require.Equal(t, 1, got.Embedded)

	// By meaning: "despacho" is not in the article, but the fake embeds it as "envío".
	found := a.search(t, a.ana, "cuanto+demora+el+despacho")
	require.NotEmpty(t, found)
	require.Equal(t, ship.ID, found[0].SourceID)
	require.Contains(t, []string{"semantic", "both"}, found[0].By)
	// By words, and never a draft.
	found = a.search(t, a.ana, "garantía")
	for _, m := range found {
		require.NotEqual(t, draft.ID, m.SourceID, "a draft is never found")
	}
	require.Equal(t, "validation_failed", testkit.Code(t, a.ana.Do(http.MethodGet, "/api/v1/knowledge/search?q=+", ""), http.StatusUnprocessableEntity))

	// A web page is fetched, cut and embedded.
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/devoluciones" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>Devoluciones</title></head><body><nav>Menú</nav>
			<main><h1>Devoluciones</h1><p>Podés devolver un producto dentro de los 30 días.</p></main></body></html>`))
	}))
	t.Cleanup(site.Close)
	page := a.source(t, `{"kind":"page","url":"`+site.URL+`/devoluciones"}`)
	require.Equal(t, "fetching", page.Status)
	waitFor(t, "page ready", func() bool {
		return a.e.Count(`SELECT count(*) FROM knowledge_sources WHERE id = $1 AND status = 'ready' AND title = 'Devoluciones'`, page.ID) == 1
	})
	a.embedded(t, "page embedded", 3)
	require.Equal(t, "knowledge_url_taken", testkit.Code(t, a.admin.Do(http.MethodPost, "/api/v1/knowledge/sources",
		`{"kind":"page","url":"`+site.URL+`/devoluciones#arriba"}`), http.StatusConflict))
	missing := a.source(t, `{"kind":"page","url":"`+site.URL+`/no-existe"}`)
	waitFor(t, "page failed", func() bool {
		return a.e.Count(`SELECT count(*) FROM knowledge_sources WHERE id = $1 AND status = 'failed' AND failure = 'not_found'`, missing.ID) == 1
	})
	require.Equal(t, http.StatusUnprocessableEntity, a.admin.Do(http.MethodPatch, "/api/v1/knowledge/sources/"+page.ID,
		`{"title":"x","version":`+strconv.Itoa(page.Version)+`}`).Code, "a page takes no edits")
	require.Equal(t, http.StatusAccepted, a.admin.Do(http.MethodPost, "/api/v1/knowledge/sources/"+missing.ID+"/refresh", "").Code)

	// The suggested reply reads what the base says about "mi pedido no llegó".
	reply := testkit.Decode[struct {
		Text    string `json:"text"`
		Sources []struct {
			SourceID string `json:"source_id"`
			Title    string `json:"title"`
		} `json:"sources"`
	}](t, a.action(a.ana, "reply", `{"request_id":"kb-1"}`), http.StatusOK)
	require.NotEmpty(t, reply.Text)
	require.NotEmpty(t, reply.Sources)
	ids := []string{}
	for _, s := range reply.Sources {
		ids = append(ids, s.SourceID)
	}
	require.Contains(t, ids, late.ID)
	require.NotContains(t, ids, draft.ID)
	require.GreaterOrEqual(t, a.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'embedding'`, a.tenant), 4)

	// An edit at the version read replaces the pieces; a stale version is refused.
	v := strconv.Itoa(ship.Version)
	edited := testkit.Decode[kbSource](t, a.admin.Do(http.MethodPatch, "/api/v1/knowledge/sources/"+ship.ID,
		`{"body":"Enviamos a todo el país en 24 horas.","version":`+v+`}`), http.StatusOK)
	require.Equal(t, ship.Version+1, edited.Version)
	require.Equal(t, "version_conflict", testkit.Code(t, a.admin.Do(http.MethodPatch, "/api/v1/knowledge/sources/"+ship.ID,
		`{"body":"otra","version":`+v+`}`), http.StatusConflict))
	waitFor(t, "edited piece", func() bool {
		return a.e.Count(`SELECT count(*) FROM knowledge_chunks WHERE source_id = $1 AND content LIKE '%24 horas%' AND embedding IS NOT NULL`, ship.ID) == 1 &&
			a.e.Count(`SELECT count(*) FROM knowledge_chunks WHERE source_id = $1`, ship.ID) == 1
	})

	// Unpublishing takes the pieces out; deleting takes the source.
	require.Equal(t, http.StatusOK, a.admin.Do(http.MethodPatch, "/api/v1/knowledge/sources/"+late.ID,
		`{"publish":false,"version":`+strconv.Itoa(late.Version)+`}`).Code)
	waitFor(t, "unpublished", func() bool {
		return a.e.Count(`SELECT count(*) FROM knowledge_chunks WHERE source_id = $1`, late.ID) == 0
	})
	require.Equal(t, http.StatusNoContent, a.admin.Do(http.MethodDelete, "/api/v1/knowledge/sources/"+page.ID, "").Code)
	require.Equal(t, 0, a.e.Count(`SELECT count(*) FROM knowledge_chunks WHERE source_id = $1`, page.ID))

	// Another company sees nothing of it.
	require.Empty(t, testkit.Decode[kbList](t, a.other.Do(http.MethodGet, "/api/v1/knowledge/sources", ""), http.StatusOK).Items)
	require.Equal(t, http.StatusNotFound, a.other.Do(http.MethodGet, "/api/v1/knowledge/sources/"+ship.ID, "").Code)
	require.Empty(t, a.search(t, a.other, "envio"))
	require.Equal(t, http.StatusNotFound, a.other.Do(http.MethodDelete, "/api/v1/knowledge/sources/"+ship.ID, "").Code)
}
