package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
)

const page = `<!doctype html><html><head><title> Envíos   y entregas </title><style>.a{}</style>
<script>var secret = 1;</script></head><body>
<header><nav><a href="/">Inicio</a> <a href="/precios">Precios</a></nav></header>
<main><h1>Envíos</h1><p>Enviamos a todo el país en <b>48 horas</b>.</p>
<ul><li>Gratis desde $50</li><li>Retiro en tienda</li></ul>
<div hidden>texto oculto</div><form><input name="q"><button>Buscar</button></form></main>
<footer>© Tienda</footer></body></html>`

func TestExtract_MainTextWithoutMenusOrScripts(t *testing.T) {
	p := Extract(page)
	if p.Title != "Envíos y entregas" {
		t.Fatalf("title = %q", p.Title)
	}
	for _, want := range []string{"Envíos", "Enviamos a todo el país en 48 horas.", "Gratis desde $50", "Retiro en tienda"} {
		if !strings.Contains(p.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, p.Text)
		}
	}
	for _, not := range []string{"secret", "Inicio", "Precios", "oculto", "Buscar", "Tienda"} {
		if strings.Contains(p.Text, not) {
			t.Errorf("text has %q:\n%s", not, p.Text)
		}
	}
	if !strings.Contains(p.Text, "\n\n") {
		t.Errorf("text has no paragraphs: %q", p.Text)
	}
}

func TestExtract_WithoutMainReadsTheBody(t *testing.T) {
	p := Extract(`<html><body><div><p>Uno</p><p>Dos</p></div></body></html>`)
	if p.Text != "Uno\n\nDos" {
		t.Fatalf("text = %q", p.Text)
	}
}

func serve(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestFetch(t *testing.T) {
	f := New(Options{AllowPrivate: true})
	ctx := context.Background()
	for _, c := range []struct {
		name    string
		h       http.HandlerFunc
		failure string
	}{
		{"ok", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(page))
		}, ""},
		{"not found", func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) }, domain.FailNotFound},
		{"forbidden", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }, domain.FailForbidden},
		{"server error", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }, domain.FailUnavailable},
		{"pdf", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF"))
		}, domain.FailNotHTML},
		{"too large", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(strings.Repeat("<p>a</p>", domain.MaxPageBytes/8+10)))
		}, domain.FailTooLarge},
		{"empty", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body><script>x</script></body></html>"))
		}, domain.FailEmpty},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, err := f.Fetch(ctx, serve(t, c.h))
			if err != nil {
				t.Fatal(err)
			}
			if p.Failure != c.failure {
				t.Fatalf("failure = %q, want %q", p.Failure, c.failure)
			}
			if c.failure == "" && !strings.Contains(p.Text, "48 horas") {
				t.Fatalf("text = %q", p.Text)
			}
		})
	}
}

func TestFetch_PrivateNetworkIsRefused(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(page))
	})
	p, err := New(Options{}).Fetch(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	if p.Failure != domain.FailPrivateNetwork {
		t.Fatalf("failure = %q, want private_network", p.Failure)
	}
}

func TestFetch_RedirectToAnotherSiteIsNotFollowed(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://elsewhere.example/", http.StatusFound)
	})
	p, err := New(Options{AllowPrivate: true}).Fetch(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	if p.Failure != domain.FailUnavailable {
		t.Fatalf("failure = %q, want unavailable", p.Failure)
	}
}
