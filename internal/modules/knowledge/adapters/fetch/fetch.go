// Package fetch reads a web page for the knowledge base (spec 0041): one GET, no redirects to
// another site, at most domain.MaxPageBytes of HTML, and the page's main text (the <main> or
// <article> part when there is one, without menus, scripts or forms). Unless AllowPrivate,
// it never dials a private address.
package fetch

import (
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/app"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
)

// Timeout bounds one fetch.
const Timeout = 15 * time.Second

// MaxRedirects is how many redirects within the same site a fetch follows.
const MaxRedirects = 3

var errPrivate = errors.New("fetch: private network")

// Options configures the fetcher.
type Options struct {
	// AllowPrivate reads pages in a private network (AI_ALLOW_PRIVATE_NETWORK: local runs).
	AllowPrivate bool
	Timeout      time.Duration
	// UserAgent names omni to the site.
	UserAgent string
}

// Fetcher implements app.Fetcher.
type Fetcher struct {
	http *http.Client
	opts Options
}

var _ app.Fetcher = (*Fetcher)(nil)

// New returns the fetcher.
func New(opts Options) *Fetcher {
	if opts.Timeout <= 0 {
		opts.Timeout = Timeout
	}
	if opts.UserAgent == "" {
		opts.UserAgent = "omni-knowledge/1.0"
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if !opts.AllowPrivate {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || private(ip) {
				return errPrivate
			}
			return nil
		}
	}
	tr := &http.Transport{
		Proxy:                 nil, // a proxy would hide the dialed address
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: opts.Timeout,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
	}
	return &Fetcher{opts: opts, http: &http.Client{
		Transport: tr,
		Timeout:   opts.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > MaxRedirects || !sameSite(req.URL, via[0].URL) {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}}
}

func private(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

// sameSite says whether a redirect stays on the host (or moves between http and https of it).
func sameSite(a, b *url.URL) bool {
	return strings.EqualFold(strings.TrimPrefix(a.Hostname(), "www."), strings.TrimPrefix(b.Hostname(), "www."))
}

// Fetch implements app.Fetcher. A page that cannot be read gives a Failure, not an error;
// the error is for a cancelled context only.
func (f *Fetcher) Fetch(ctx context.Context, raw string) (app.Page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return app.Page{Failure: domain.FailNotFound}, nil
	}
	req.Header.Set("User-Agent", f.opts.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	res, err := f.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return app.Page{}, ctx.Err()
		}
		return app.Page{Failure: failure(err)}, nil
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return app.Page{Failure: domain.FailNotFound}, nil
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return app.Page{Failure: domain.FailForbidden}, nil
	case res.StatusCode < 200 || res.StatusCode > 299:
		return app.Page{Failure: domain.FailUnavailable}, nil
	}
	if mt, _, err := mime.ParseMediaType(res.Header.Get("Content-Type")); err != nil || (mt != "text/html" && mt != "application/xhtml+xml") {
		return app.Page{Failure: domain.FailNotHTML}, nil
	}
	if res.ContentLength > domain.MaxPageBytes {
		return app.Page{Failure: domain.FailTooLarge}, nil
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, domain.MaxPageBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return app.Page{}, ctx.Err()
		}
		return app.Page{Failure: failure(err)}, nil
	}
	if len(body) > domain.MaxPageBytes {
		return app.Page{Failure: domain.FailTooLarge}, nil
	}
	if !utf8.Valid(body) {
		body = []byte(strings.ToValidUTF8(string(body), " "))
	}
	page := Extract(string(body))
	if page.Text == "" {
		page.Failure = domain.FailEmpty
	}
	return page, nil
}

func failure(err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, errPrivate):
		return domain.FailPrivateNetwork
	case errors.As(err, &ne) && ne.Timeout(), errors.Is(err, context.DeadlineExceeded):
		return domain.FailTimeout
	}
	return domain.FailUnavailable
}

// skipped are elements whose text is not part of the page's content.
var skipped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true, atom.Svg: true, atom.Iframe: true,
	atom.Nav: true, atom.Header: true, atom.Footer: true, atom.Aside: true, atom.Form: true, atom.Button: true,
	atom.Select: true, atom.Head: true, atom.Object: true, atom.Canvas: true,
}

// blocks end a paragraph.
var blocks = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Section: true, atom.Article: true, atom.Main: true, atom.Li: true,
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true, atom.Br: true,
	atom.Tr: true, atom.Table: true, atom.Ul: true, atom.Ol: true, atom.Dl: true, atom.Dt: true, atom.Dd: true,
	atom.Td: true, atom.Th: true, atom.Blockquote: true, atom.Pre: true, atom.Hr: true, atom.Figcaption: true, atom.Details: true, atom.Summary: true,
}

// Extract takes the title and the main text of an HTML page, as paragraphs separated by blank
// lines and cut to domain.MaxBody.
func Extract(doc string) app.Page {
	root, err := html.Parse(strings.NewReader(doc))
	if err != nil {
		return app.Page{}
	}
	var title string
	var main, article, body *html.Node
	var find func(n *html.Node)
	find = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Title:
				if title == "" && n.FirstChild != nil {
					title = n.FirstChild.Data
				}
			case atom.Main:
				if main == nil {
					main = n
				}
			case atom.Article:
				if article == nil {
					article = n
				}
			case atom.Body:
				body = n
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(root)
	from := main
	if from == nil {
		from = article
	}
	if from == nil {
		from = body
	}
	if from == nil {
		from = root
	}
	var paras []string
	var cur strings.Builder
	flush := func() {
		if p := strings.Join(strings.Fields(cur.String()), " "); p != "" {
			paras = append(paras, p)
		}
		cur.Reset()
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			cur.WriteString(n.Data)
			return
		case html.ElementNode:
			if skipped[n.DataAtom] || hidden(n) {
				return
			}
		}
		block := n.Type == html.ElementNode && blocks[n.DataAtom]
		if block {
			flush()
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if block {
			flush()
		}
	}
	walk(from)
	flush()
	text := strings.Join(paras, "\n\n")
	if r := []rune(text); len(r) > domain.MaxBody {
		text = string(r[:domain.MaxBody])
	}
	title = strings.Join(strings.Fields(title), " ")
	if r := []rune(title); len(r) > 200 {
		title = string(r[:200])
	}
	return app.Page{Title: title, Text: text}
}

// hidden is an element the page hides from readers.
func hidden(n *html.Node) bool {
	for _, a := range n.Attr {
		switch strings.ToLower(a.Key) {
		case "hidden":
			return true
		case "aria-hidden":
			if strings.EqualFold(a.Val, "true") {
				return true
			}
		}
	}
	return false
}
