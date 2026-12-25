//go:build integration

package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type helpCenter struct {
	Stored  bool   `json:"stored"`
	Enabled bool   `json:"enabled"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	HasLogo bool   `json:"has_logo"`
	Version int    `json:"version"`
}

type kbCategory struct {
	ID      string `json:"id"`
	Slug    string `json:"slug"`
	Version int    `json:"version"`
}

type kbPublicSource struct {
	ID      string  `json:"id"`
	Public  *bool   `json:"public"`
	Slug    *string `json:"slug"`
	Version int     `json:"version"`
}

const browser = "Mozilla/5.0 (X11; Linux x86_64) Firefox/140.0"

// visit asks for a public page as a visitor from ip with the browser ua.
func visit(h http.Handler, method, path, ua, ip string, form url.Values) *httptest.ResponseRecorder {
	var r *http.Request
	if form != nil {
		r = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	r.Header.Set("User-Agent", ua)
	r.RemoteAddr = ip + ":40000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

var voteToken = regexp.MustCompile(`name="token" value="([0-9a-f]+)"`)

// TestHelpCenter_PublicPages covers spec 0049 end to end: an admin turns the help center on,
// files a published article in a category and makes it public; a visitor reads it without a
// session, finds it by its words and by meaning, and votes; a reader counts once a day; old
// addresses redirect; drafts, unpublished articles and a center turned off answer 404; and the
// address of one company never shows an article of another.
func TestHelpCenter_PublicPages(t *testing.T) {
	a := kbEnv(t)
	h := a.e.Handler

	def := testkit.Decode[helpCenter](t, a.ana.Do(http.MethodGet, "/api/v1/help-center", ""), http.StatusOK)
	require.False(t, def.Stored)
	require.Equal(t, "acme", def.Slug, "the default address is the company's name")
	require.Equal(t, http.StatusForbidden, a.ana.Do(http.MethodPut, "/api/v1/help-center",
		`{"enabled":true,"slug":"acme","name":"Ayuda","version":0}`).Code, "agents do not configure it")
	require.Equal(t, "validation_failed", testkit.Code(t, a.admin.Do(http.MethodPut, "/api/v1/help-center",
		`{"enabled":true,"slug":"admin","name":"Ayuda","version":0}`), http.StatusUnprocessableEntity), "a reserved address")
	hc := testkit.Decode[helpCenter](t, a.admin.Do(http.MethodPut, "/api/v1/help-center",
		`{"enabled":true,"slug":"acme-ayuda","name":"Ayuda de Acme","welcome":"¿En qué te ayudamos?","color":"#0E7490","version":0}`), http.StatusOK)
	require.True(t, hc.Stored)
	require.Equal(t, "slug_taken", testkit.Code(t, a.other.Do(http.MethodPut, "/api/v1/help-center",
		`{"enabled":true,"slug":"acme-ayuda","name":"Beta","version":0}`), http.StatusConflict), "an address is unique in the installation")

	cat := testkit.Decode[kbCategory](t, a.admin.Do(http.MethodPost, "/api/v1/knowledge/categories", `{"name":"Envíos y entregas"}`), http.StatusCreated)
	require.Equal(t, "envios-y-entregas", cat.Slug)

	ship := a.source(t, `{"kind":"article","title":"¿Hacen envíos a domicilio?","body":"Sí, **enviamos** a todo el país en 48 horas.\n\n<script>alert(1)</script>\n\n[Seguimiento](https://correo.example/seguir)","publish":true}`)
	draft := a.source(t, `{"kind":"article","title":"Garantía","body":"Doce meses de garantía.","publish":false}`)
	require.Equal(t, "validation_failed", testkit.Code(t, a.admin.Do(http.MethodPatch, "/api/v1/knowledge/sources/"+draft.ID,
		`{"public":true,"version":`+strconv.Itoa(draft.Version)+`}`), http.StatusUnprocessableEntity), "a draft cannot be public")
	pub := testkit.Decode[kbPublicSource](t, a.admin.Do(http.MethodPatch, "/api/v1/knowledge/sources/"+ship.ID,
		`{"public":true,"category_id":"`+cat.ID+`","version":`+strconv.Itoa(ship.Version)+`}`), http.StatusOK)
	require.True(t, *pub.Public)
	require.Equal(t, "hacen-envios-a-domicilio", *pub.Slug, "the address is made of the title")
	a.embedded(t, "the article embedded", 1)

	// Without a session.
	home := visit(h, http.MethodGet, "/help/acme-ayuda", browser, "203.0.113.10", nil)
	require.Equal(t, http.StatusOK, home.Code, home.Body.String())
	require.Contains(t, home.Body.String(), "¿Hacen envíos a domicilio?")
	require.Contains(t, home.Body.String(), "Envíos y entregas")
	require.NotContains(t, home.Body.String(), "Garantía", "a draft is never shown")
	require.Contains(t, home.Header().Get("Content-Security-Policy"), "default-src 'none'")
	require.Contains(t, home.Header().Get("Cache-Control"), "max-age=300")
	etag := home.Header().Get("ETag")
	require.NotEmpty(t, etag)
	again := httptest.NewRequest(http.MethodGet, "/help/acme-ayuda", nil)
	again.Header.Set("If-None-Match", etag)
	again.Header.Set("User-Agent", browser)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, again)
	require.Equal(t, http.StatusNotModified, rec.Code)

	art := visit(h, http.MethodGet, "/help/acme-ayuda/a/hacen-envios-a-domicilio", browser, "203.0.113.10", nil)
	require.Equal(t, http.StatusOK, art.Code, art.Body.String())
	body := art.Body.String()
	require.Contains(t, body, "<strong>enviamos</strong>")
	require.NotContains(t, body, "<script>alert", "the sanitizer drops scripts")
	require.Contains(t, body, `rel="nofollow`)
	// Ten loads of the same reader count one view; another browser is another reader; a bot none.
	for range 9 {
		visit(h, http.MethodGet, "/help/acme-ayuda/a/hacen-envios-a-domicilio", browser, "203.0.113.10", nil)
	}
	visit(h, http.MethodGet, "/help/acme-ayuda/a/hacen-envios-a-domicilio", "Mozilla/5.0 Safari/605.1", "203.0.113.11", nil)
	visit(h, http.MethodGet, "/help/acme-ayuda/a/hacen-envios-a-domicilio", "Googlebot/2.1", "66.249.66.1", nil)
	require.Equal(t, 2, a.e.Count(`SELECT count(*) FROM knowledge_daily_stats WHERE tenant_id = $1 AND viewed`, a.tenant))

	// Votes: the page's token, many at once from the same reader give one row and one vote.
	m := voteToken.FindStringSubmatch(body)
	require.Len(t, m, 2)
	require.Equal(t, http.StatusBadRequest, visit(h, http.MethodPost, "/help/acme-ayuda/a/hacen-envios-a-domicilio/vote", browser, "203.0.113.10",
		url.Values{"vote": {"yes"}, "token": {"0000"}}).Code, "a vote needs the page's token")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v := "yes"
			if i%2 == 1 {
				v = "no"
			}
			visit(h, http.MethodPost, "/help/acme-ayuda/a/hacen-envios-a-domicilio/vote", browser, "203.0.113.10", url.Values{"vote": {v}, "token": {m[1]}})
		}()
	}
	wg.Wait()
	voted := visit(h, http.MethodPost, "/help/acme-ayuda/a/hacen-envios-a-domicilio/vote", browser, "203.0.113.10", url.Values{"vote": {"no"}, "token": {m[1]}})
	require.Equal(t, http.StatusSeeOther, voted.Code)
	require.Equal(t, "/help/acme-ayuda/a/hacen-envios-a-domicilio?voted=1#feedback", voted.Header().Get("Location"))
	require.Equal(t, 1, a.e.Count(`SELECT count(*) FROM knowledge_daily_stats WHERE tenant_id = $1 AND vote IS NOT NULL`, a.tenant))
	stats := testkit.Decode[struct {
		Views, Yes, No int
		Helpful        *int
	}](t, a.ana.Do(http.MethodGet, "/api/v1/knowledge/sources/"+ship.ID+"/stats", ""), http.StatusOK)
	require.Equal(t, 2, stats.Views)
	require.Equal(t, 0, stats.Yes)
	require.Equal(t, 1, stats.No)
	require.Equal(t, 0, *stats.Helpful)

	// Search: by words, and by meaning with the fake's synonyms ("despacho" embeds as "envío").
	found := visit(h, http.MethodGet, "/help/acme-ayuda/search?q=domicilio", browser, "203.0.113.10", nil)
	require.Equal(t, http.StatusOK, found.Code)
	require.Contains(t, found.Body.String(), "/help/acme-ayuda/a/hacen-envios-a-domicilio")
	require.Equal(t, "noindex", found.Header().Get("X-Robots-Tag"))
	semantic := visit(h, http.MethodGet, "/help/acme-ayuda/search?q=despacho", browser, "203.0.113.10", nil)
	require.Contains(t, semantic.Body.String(), "/help/acme-ayuda/a/hacen-envios-a-domicilio")
	none := visit(h, http.MethodGet, "/help/acme-ayuda/search?q=garantía", browser, "203.0.113.10", nil)
	require.NotContains(t, none.Body.String(), "Garantía</strong>", "search never finds a draft")

	site := visit(h, http.MethodGet, "/help/acme-ayuda/sitemap.xml", browser, "203.0.113.10", nil)
	require.Equal(t, http.StatusOK, site.Code)
	require.Contains(t, site.Body.String(), "/help/acme-ayuda/a/hacen-envios-a-domicilio")
	require.Contains(t, site.Body.String(), "/help/acme-ayuda/c/envios-y-entregas")

	// Another company: its own center, and its article never shows under Acme's address.
	beta := testkit.Decode[kbSource](t, a.other.Do(http.MethodPost, "/api/v1/knowledge/sources",
		`{"kind":"article","title":"Precios de Beta","body":"Secreto de Beta.","publish":true}`), http.StatusCreated)
	require.Equal(t, http.StatusOK, a.other.Do(http.MethodPatch, "/api/v1/knowledge/sources/"+beta.ID,
		`{"public":true,"version":`+strconv.Itoa(beta.Version)+`}`).Code)
	require.Equal(t, http.StatusOK, a.other.Do(http.MethodPut, "/api/v1/help-center", `{"enabled":true,"slug":"beta","name":"Beta","version":0}`).Code)
	require.Equal(t, http.StatusOK, visit(h, http.MethodGet, "/help/beta/a/precios-de-beta", browser, "203.0.113.10", nil).Code)
	require.Equal(t, http.StatusNotFound, visit(h, http.MethodGet, "/help/acme-ayuda/a/precios-de-beta", browser, "203.0.113.10", nil).Code)
	require.NotContains(t, visit(h, http.MethodGet, "/help/acme-ayuda/search?q=secreto", browser, "203.0.113.10", nil).Body.String(), "Precios de Beta")
	require.Equal(t, http.StatusNotFound, a.other.Do(http.MethodGet, "/api/v1/knowledge/sources/"+ship.ID+"/stats", "").Code)

	// A new address: the old one redirects with the rest of the path.
	hc = testkit.Decode[helpCenter](t, a.admin.Do(http.MethodPut, "/api/v1/help-center",
		`{"enabled":true,"slug":"acme","name":"Ayuda de Acme","version":`+strconv.Itoa(hc.Version)+`}`), http.StatusOK)
	old := visit(h, http.MethodGet, "/help/acme-ayuda/a/hacen-envios-a-domicilio", browser, "203.0.113.10", nil)
	require.Equal(t, http.StatusMovedPermanently, old.Code)
	require.Equal(t, "/help/acme/a/hacen-envios-a-domicilio", old.Header().Get("Location"))
	require.Equal(t, "slug_taken", testkit.Code(t, a.other.Do(http.MethodPut, "/api/v1/help-center",
		`{"enabled":true,"slug":"acme-ayuda","name":"Beta","version":1}`), http.StatusConflict), "an old address stays Acme's while it redirects")

	// A new article address: the old one redirects to it.
	src := testkit.Decode[kbPublicSource](t, a.admin.Do(http.MethodGet, "/api/v1/knowledge/sources/"+ship.ID, ""), http.StatusOK)
	require.Equal(t, http.StatusOK, a.admin.Do(http.MethodPatch, "/api/v1/knowledge/sources/"+ship.ID,
		`{"slug":"envios","version":`+strconv.Itoa(src.Version)+`}`).Code)
	moved := visit(h, http.MethodGet, "/help/acme/a/hacen-envios-a-domicilio", browser, "203.0.113.10", nil)
	require.Equal(t, http.StatusMovedPermanently, moved.Code)
	require.Equal(t, "/help/acme/a/envios", moved.Header().Get("Location"))

	// The logo is told by its bytes.
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	require.Equal(t, "validation_failed", testkit.Code(t, a.admin.Upload("/api/v1/help-center/logo", "file", "logo.svg", []byte("<svg/>")), http.StatusUnprocessableEntity))
	logo := testkit.Decode[helpCenter](t, a.admin.Upload("/api/v1/help-center/logo", "file", "logo.png", png), http.StatusOK)
	require.True(t, logo.HasLogo)
	got := visit(h, http.MethodGet, "/help/acme/logo", browser, "203.0.113.10", nil)
	require.Equal(t, http.StatusOK, got.Code)
	require.Equal(t, "image/png", got.Header().Get("Content-Type"))

	// Unpublished: 404 and out of the sitemap; the mark stays for when it is published again.
	src = testkit.Decode[kbPublicSource](t, a.admin.Do(http.MethodGet, "/api/v1/knowledge/sources/"+ship.ID, ""), http.StatusOK)
	require.Equal(t, http.StatusOK, a.admin.Do(http.MethodPatch, "/api/v1/knowledge/sources/"+ship.ID,
		`{"publish":false,"version":`+strconv.Itoa(src.Version)+`}`).Code)
	require.Equal(t, http.StatusNotFound, visit(h, http.MethodGet, "/help/acme/a/envios", browser, "203.0.113.10", nil).Code)
	require.NotContains(t, visit(h, http.MethodGet, "/help/acme/sitemap.xml", browser, "203.0.113.10", nil).Body.String(), "/a/envios")
	src = testkit.Decode[kbPublicSource](t, a.admin.Do(http.MethodGet, "/api/v1/knowledge/sources/"+ship.ID, ""), http.StatusOK)
	require.True(t, *src.Public)

	// Turned off: every page is a 404, like an address of no center.
	logo = testkit.Decode[helpCenter](t, a.admin.Do(http.MethodGet, "/api/v1/help-center", ""), http.StatusOK)
	require.Equal(t, http.StatusOK, a.admin.Do(http.MethodPut, "/api/v1/help-center",
		`{"enabled":false,"slug":"acme","name":"Ayuda de Acme","version":`+strconv.Itoa(logo.Version)+`}`).Code)
	require.Equal(t, http.StatusNotFound, visit(h, http.MethodGet, "/help/acme", browser, "203.0.113.10", nil).Code)
	require.Equal(t, http.StatusNotFound, visit(h, http.MethodGet, "/help/nadie", browser, "203.0.113.10", nil).Code)
}
