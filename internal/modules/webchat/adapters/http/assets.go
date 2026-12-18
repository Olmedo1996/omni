package http

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
)

// Files of the built widget in the assets directory (web/apps/widget/dist).
const (
	FileFrame = "frame.html"
	FileSDK   = "sdk.js"
	DirAssets = "assets"
)

// Assets serves the built widget: the script for the sites, the page of the iframe with
// the Content-Security-Policy of its widget, and the hashed files of that page.
type Assets struct {
	Dir    string
	Server *Server

	once  sync.Once
	frame []byte
	err   error
}

// Mount registers GET /widget/sdk.js, /widget/frame and /widget/assets/*. Without a
// directory nothing is registered (development serves the widget from Vite).
func (a *Assets) Mount(r chi.Router) {
	if a.Dir == "" {
		return
	}
	r.Get("/widget/sdk.js", a.sdk)
	r.Get("/widget/frame", a.page)
	files := http.StripPrefix("/widget/assets/", http.FileServer(noDirs{http.Dir(filepath.Join(a.Dir, DirAssets))}))
	r.Get("/widget/assets/*", func(w http.ResponseWriter, r *http.Request) {
		// Names carry a content hash, so a file never changes.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		files.ServeHTTP(w, r)
	})
}

func (a *Assets) sdk(w http.ResponseWriter, r *http.Request) {
	// Short cache: a new release reaches the sites within minutes.
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	http.ServeFile(w, r, filepath.Join(a.Dir, FileSDK))
}

// page serves the iframe document. Only the widget's sites may frame it
// (frame-ancestors); an unknown or turned-off widget gets 404 and may be framed nowhere.
func (a *Assets) page(w http.ResponseWriter, r *http.Request) {
	a.once.Do(func() { a.frame, a.err = os.ReadFile(filepath.Join(a.Dir, FileFrame)) })
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	if a.err != nil {
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		a.Server.fail(w, r, a.err)
		return
	}
	ancestors, err := a.Server.Svc.Frame(r.Context(), r.URL.Query().Get("key"))
	if err != nil {
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		http.NotFound(w, r)
		return
	}
	h.Set("Content-Security-Policy", FramePolicy(ancestors, a.Server.Origin))
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(a.frame)
}

// FramePolicy is the Content-Security-Policy of the iframe page: its own scripts and
// styles, calls and socket to its own origin, framed only by the widget's sites. Pictures of
// the conversation are fetched with the visitor's token and shown as blob URLs (spec 0029).
func FramePolicy(ancestors, origin string) string {
	ws := strings.Replace(strings.Replace(origin, "https://", "wss://", 1), "http://", "ws://", 1)
	return strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob:",
		"connect-src 'self' " + ws,
		"base-uri 'none'",
		"form-action 'none'",
		"object-src 'none'",
		"frame-ancestors " + ancestors,
	}, "; ")
}

// noDirs refuses directories, so the file server never lists one.
type noDirs struct{ fs http.FileSystem }

func (n noDirs) Open(name string) (http.File, error) {
	f, err := n.fs.Open(name)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		_ = f.Close()
		return nil, errors.Join(os.ErrNotExist, err)
	}
	return f, nil
}
