// Package helpweb serves the public help center (spec 0049): pages rendered on the server with
// html/template, readable without JavaScript, under /help/{slug} on the panel's domain. There
// is no session: the address carries the company, and every read runs inside that company.
package helpweb

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/app"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

// Rate limit policies of the public pages, per client IP (spec 0049 §4).
const (
	PolicyRead   = "help_public_read"
	PolicySearch = "help_public_search"
	PolicyVote   = "help_public_vote"
)

// Limits are the policies of the public pages.
func Limits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{
		PolicyRead:   {Rate: 120, Period: time.Minute},
		PolicySearch: {Rate: 30, Period: time.Minute},
		PolicyVote:   {Rate: 20, Period: time.Minute},
	}
}

// Limiter spends one event of value under a policy.
type Limiter interface {
	Allow(ctx context.Context, policy, value string) (allowed bool, retryAfter time.Duration)
}

// UseCases are the public use cases (*app.Service).
type UseCases interface {
	Home(ctx context.Context, slug string) (app.HomePage, error)
	Category(ctx context.Context, slug, category string) (app.CategoryPage, error)
	Article(ctx context.Context, slug, article string, v app.Visitor) (app.ArticlePage, error)
	Vote(ctx context.Context, slug, article string, vote domain.Vote, token string, v app.Visitor) (string, error)
	PublicSearch(ctx context.Context, slug, query string) (app.SearchPage, error)
	Sitemap(ctx context.Context, slug string) (app.SitemapPage, error)
	PublicLogo(ctx context.Context, slug string) ([]byte, string, time.Time, error)
}

// Handler serves the pages.
type Handler struct {
	Svc            UseCases
	Limiter        Limiter
	TrustedProxies []netip.Prefix
	Logger         *slog.Logger
	// PublicURL is the panel's origin (APP_PUBLIC_URL), for the absolute addresses of the
	// sitemap and the canonical links.
	PublicURL string
	// WidgetOrigin serves the web chat of «Escribinos».
	WidgetOrigin string
}

//go:embed templates/pages.html templates/style.css
var files embed.FS

var (
	pages = func() map[string]*template.Template {
		base := template.Must(template.New("pages.html").ParseFS(files, "templates/pages.html"))
		out := map[string]*template.Template{}
		for _, name := range []string{"home", "category", "article", "search", "error"} {
			t := template.Must(base.Clone())
			template.Must(t.New("content").Parse(`{{template "` + name + `-content" .}}`))
			out[name] = t
		}
		return out
	}()
	css = func() template.CSS {
		b, err := files.ReadFile("templates/style.css")
		if err != nil {
			panic(err)
		}
		return template.CSS(b) //nolint:gosec // our own file
	}()
	meter          = otel.Meter("github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/helpweb")
	rateLimited, _ = meter.Int64Counter("omni.help.rate_limited", metric.WithDescription("Help center requests refused by the per-IP limit."))
)

// Mount registers the pages.
func (h *Handler) Mount(r chi.Router) {
	r.Get("/help/{slug}", h.home)
	r.Get("/help/{slug}/c/{category}", h.category)
	r.Get("/help/{slug}/a/{article}", h.article)
	r.Post("/help/{slug}/a/{article}/vote", h.vote)
	r.Get("/help/{slug}/search", h.search)
	r.Get("/help/{slug}/sitemap.xml", h.sitemap)
	r.Get("/help/{slug}/logo", h.logo)
}

// view is what every page template reads.
type view struct {
	Lang, Title, Description, Canonical, Query, SearchTitle, Updated string
	Base, Nonce, WidgetKey, WidgetOrigin                             string
	ErrTitle, ErrText                                                string
	Brand, OnBrand, CSS                                              template.CSS
	Hero, NoIndex, Voted                                             bool
	Center                                                           domain.HelpCenter
	T                                                                map[string]string
	Page                                                             any
	Body                                                             template.HTML
}

func (h *Handler) view(r *http.Request, c app.Center) view {
	return view{
		Lang: lang(c.Locale), Base: "/help/" + c.Settings.Slug, Nonce: nonce(), WidgetKey: c.WidgetKey, WidgetOrigin: h.WidgetOrigin,
		Brand: template.CSS(c.Settings.Color), OnBrand: onBrand(c.Settings.Color), CSS: css, //nolint:gosec // a validated #rrggbb
		Center: c.Settings, NoIndex: c.Settings.NoIndex, T: texts[lang(c.Locale)], Query: r.URL.Query().Get("q"),
	}
}

func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, PolicyRead) {
		return
	}
	p, err := h.Svc.Home(r.Context(), chi.URLParam(r, "slug"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	v := h.view(r, p.Center)
	v.Page, v.Hero, v.Description, v.Query = p, true, p.Center.Settings.Welcome, ""
	v.Canonical = h.abs(v.Base)
	h.render(w, r, "home", v, http.StatusOK, "public")
}

func (h *Handler) category(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, PolicyRead) {
		return
	}
	p, err := h.Svc.Category(r.Context(), chi.URLParam(r, "slug"), chi.URLParam(r, "category"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	v := h.view(r, p.Center)
	v.Page, v.Title, v.Description, v.Query = p, p.Category.Name, p.Category.Description, ""
	v.Canonical = h.abs(v.Base + "/c/" + p.Category.Slug)
	h.render(w, r, "category", v, http.StatusOK, "public")
}

func (h *Handler) article(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, PolicyRead) {
		return
	}
	p, err := h.Svc.Article(r.Context(), chi.URLParam(r, "slug"), chi.URLParam(r, "article"), h.visitor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	v := h.view(r, p.Center)
	v.Page, v.Title, v.Query = p, p.Article.Title, ""
	v.Body = Article(p.Article.Body)
	v.Description = excerpt(Plain(p.Article.Body), 160)
	v.Updated = p.Article.UpdatedAt.UTC().Format("2006-01-02")
	v.Voted = r.URL.Query().Get("voted") == "1"
	v.Canonical = h.abs(v.Base + "/a/" + p.Article.Slug)
	// The vote form carries this reader's token: the page is the reader's own.
	h.render(w, r, "article", v, http.StatusOK, "private")
}

func (h *Handler) vote(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, PolicyVote) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		h.fail(w, r, &domain.ValidationError{Fields: []domain.FieldError{{Field: "vote", Code: "invalid"}}})
		return
	}
	vote, ok := domain.ParseVote(r.PostForm.Get("vote"))
	if !ok {
		h.fail(w, r, &domain.ValidationError{Fields: []domain.FieldError{{Field: "vote", Code: "invalid"}}})
		return
	}
	slug := chi.URLParam(r, "slug")
	current, err := h.Svc.Vote(r.Context(), slug, chi.URLParam(r, "article"), vote, r.PostForm.Get("token"), h.visitor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/help/"+url.PathEscape(strings.ToLower(slug))+"/a/"+url.PathEscape(current)+"?voted=1#feedback", http.StatusSeeOther)
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, PolicySearch) {
		return
	}
	p, err := h.Svc.PublicSearch(r.Context(), chi.URLParam(r, "slug"), r.URL.Query().Get("q"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	v := h.view(r, p.Center)
	v.Page, v.Query, v.NoIndex = p, p.Query, true
	v.Title = p.Query
	v.SearchTitle = fmt.Sprintf(v.T["search_title"], p.Query)
	h.render(w, r, "search", v, http.StatusOK, "private")
}

type urlset struct {
	XMLName xml.Name `xml:"urlset"`
	NS      string   `xml:"xmlns,attr"`
	URLs    []sitemapURL
}

type sitemapURL struct {
	XMLName xml.Name `xml:"url"`
	Loc     string   `xml:"loc"`
	LastMod string   `xml:"lastmod,omitempty"`
}

func (h *Handler) sitemap(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, PolicyRead) {
		return
	}
	p, err := h.Svc.Sitemap(r.Context(), chi.URLParam(r, "slug"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	base := "/help/" + p.Center.Settings.Slug
	set := urlset{NS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	if !p.Center.Settings.NoIndex {
		set.URLs = append(set.URLs, sitemapURL{Loc: h.abs(base)})
		for _, c := range p.Categories {
			set.URLs = append(set.URLs, sitemapURL{Loc: h.abs(base + "/c/" + c.Slug)})
		}
		for _, it := range p.Items {
			set.URLs = append(set.URLs, sitemapURL{Loc: h.abs(base + "/a/" + it.Slug), LastMod: it.UpdatedAt.UTC().Format("2006-01-02")})
		}
	}
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	if err := xml.NewEncoder(&buf).Encode(set); err != nil {
		h.fail(w, r, err)
		return
	}
	h.write(w, r, buf.Bytes(), "application/xml; charset=utf-8", http.StatusOK, "public")
}

func (h *Handler) logo(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, PolicyRead) {
		return
	}
	data, typ, _, err := h.Svc.PublicLogo(r.Context(), chi.URLParam(r, "slug"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.write(w, r, data, typ, http.StatusOK, "public")
}

// render writes a page with the headers of a public page (§7).
func (h *Handler) render(w http.ResponseWriter, r *http.Request, name string, v view, status int, cache string) {
	// The page is rendered with a placeholder for the nonce, so its ETag stays the same from
	// one load to the next; each response then gets a fresh nonce.
	fresh := nonce()
	v.Nonce = noncePlaceholder
	var buf bytes.Buffer
	if err := pages[name].ExecuteTemplate(&buf, "layout", v); err != nil {
		h.Logger.ErrorContext(r.Context(), "help center page", "page", name, "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	tag := etag(buf.Bytes())
	v.Nonce = fresh
	hdr := w.Header()
	hdr.Set("Content-Security-Policy", h.csp(v))
	if v.NoIndex {
		hdr.Set("X-Robots-Tag", "noindex")
	}
	body := bytes.ReplaceAll(buf.Bytes(), []byte(noncePlaceholder), []byte(fresh))
	h.send(w, r, body, tag, "text/html; charset=utf-8", status, cache)
}

// noncePlaceholder stands for the nonce while a page renders; it never reaches a reader.
const noncePlaceholder = "omniNoncePlaceholder0000"

func etag(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:12]) + `"`
}

// csp allows the page's own styles and the web chat of «Escribinos», and nothing else.
func (h *Handler) csp(v view) string {
	script, frame, connect := "'none'", "'none'", "'none'"
	if v.WidgetKey != "" && h.WidgetOrigin != "" {
		script = "'nonce-" + v.Nonce + "' " + h.WidgetOrigin
		frame, connect = h.WidgetOrigin, h.WidgetOrigin
	}
	return "default-src 'none'; style-src 'nonce-" + v.Nonce + "'; img-src 'self' https: data:; script-src " + script +
		"; frame-src " + frame + "; connect-src " + connect + "; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
}

// write sends body with an ETag and a short cache: five minutes, shared ("public") or for the
// reader only ("private"). A request with the same ETag gets 304.
func (h *Handler) write(w http.ResponseWriter, r *http.Request, body []byte, contentType string, status int, cache string) {
	h.send(w, r, body, etag(body), contentType, status, cache)
}

func (h *Handler) send(w http.ResponseWriter, r *http.Request, body []byte, tag, contentType string, status int, cache string) {
	hdr := w.Header()
	hdr.Set("Content-Type", contentType)
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	if status == http.StatusOK {
		hdr.Set("ETag", tag)
		hdr.Set("Cache-Control", cache+", max-age=300")
		if match := r.Header.Get("If-None-Match"); match != "" && strings.Contains(match, tag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	} else {
		hdr.Set("Cache-Control", "no-store")
	}
	hdr.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body) //nolint:gosec // a page html/template rendered, our XML or the stored logo
	}
}

// fail answers the error of a page: a redirect for an old address, a page for the rest. A
// center turned off and an address of none answer the same 404.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var moved *app.MovedError
	if errors.As(err, &moved) {
		target := "/help/" + url.PathEscape(moved.Slug)
		switch {
		case moved.Article != "":
			target += "/a/" + url.PathEscape(moved.Article)
		default:
			if rest := afterSlug(r.URL.Path); rest != "" {
				target += rest
			}
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
		}
		w.Header().Set("Cache-Control", "public, max-age=300")
		http.Redirect(w, r, target, http.StatusMovedPermanently) //nolint:gosec // always a path under /help/ of this site
		return
	}
	locale := "es"
	status, title, text := http.StatusServiceUnavailable, "unavailable", "unavailable_txt"
	var ve *domain.ValidationError
	switch {
	case errors.Is(err, domain.ErrNotFound):
		status, title, text = http.StatusNotFound, "not_found", "not_found_text"
	case errors.As(err, &ve):
		status, title, text = http.StatusBadRequest, "vote_failed", "bad_vote"
	default:
		h.Logger.ErrorContext(r.Context(), "help center page failed", "error", err)
	}
	v := view{Lang: locale, Nonce: nonce(), T: texts[locale], ErrTitle: t(locale, title), ErrText: t(locale, text), NoIndex: true,
		Brand: template.CSS(domain.DefaultColor), OnBrand: "#ffffff", CSS: css, Center: domain.HelpCenter{Color: domain.DefaultColor}} //nolint:gosec // a constant color
	v.Title = v.ErrTitle
	h.render(w, r, "error", v, status, "")
}

// afterSlug is what follows /help/{slug} in path ("/a/x", "/search"), for redirects.
func afterSlug(path string) string {
	rest := strings.TrimPrefix(path, "/help/")
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		return rest[i:]
	}
	return ""
}

func (h *Handler) allow(w http.ResponseWriter, r *http.Request, policy string) bool {
	if h.Limiter == nil {
		return true
	}
	ok, retry := h.Limiter.Allow(r.Context(), policy, "ip:"+httpx.ClientIP(r, h.TrustedProxies).String())
	if ok {
		return true
	}
	rateLimited.Add(r.Context(), 1)
	w.Header().Set("Retry-After", strconv.Itoa(max(int(retry.Seconds()), 1)))
	locale := "es"
	v := view{Lang: locale, Nonce: nonce(), T: texts[locale], ErrTitle: t(locale, "busy"), ErrText: t(locale, "busy_text"), NoIndex: true,
		Brand: template.CSS(domain.DefaultColor), OnBrand: "#ffffff", CSS: css, Center: domain.HelpCenter{Color: domain.DefaultColor}} //nolint:gosec // a constant color
	h.render(w, r, "error", v, http.StatusTooManyRequests, "")
	return false
}

func (h *Handler) visitor(r *http.Request) app.Visitor {
	return app.Visitor{IP: httpx.ClientIP(r, h.TrustedProxies).String(), UserAgent: r.UserAgent()}
}

func (h *Handler) abs(path string) string {
	return strings.TrimRight(h.PublicURL, "/") + path
}

func nonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return base64.RawStdEncoding.EncodeToString(b)
}

// onBrand is the text color that reads on the brand color: black on light colors, white on
// dark ones (relative luminance, WCAG).
func onBrand(hex string) template.CSS {
	if len(hex) != 7 {
		return "#ffffff"
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return "#ffffff"
	}
	lin := func(c uint64) float64 {
		x := float64(c) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	l := 0.2126*lin(v>>16&0xff) + 0.7152*lin(v>>8&0xff) + 0.0722*lin(v&0xff)
	if l > 0.4 {
		return "#0f172a"
	}
	return "#ffffff"
}

// excerpt cuts s at a word under n characters.
func excerpt(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndexByte(cut, ' '); i > n/2 {
		cut = cut[:i]
	}
	return cut + "…"
}
