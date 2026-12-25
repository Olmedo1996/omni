// Package domain holds the rules of the knowledge base (spec 0041): its sources (articles, FAQs
// and web pages), how they are cut into chunks, and how the two kinds of search are mixed.
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Kind is the kind of a source.
type Kind string

// The kinds of source.
const (
	KindArticle Kind = "article"
	KindFAQ     Kind = "faq"
	KindPage    Kind = "page"
	// KindPDF is the text taken from a PDF file (ADR-0049); the file itself is not kept.
	KindPDF Kind = "pdf"
)

// Valid reports whether k is a kind.
func (k Kind) Valid() bool { return k == KindArticle || k == KindFAQ || k == KindPage || k == KindPDF }

// Written reports whether k is kept as a draft or published (everything but a page).
func (k Kind) Written() bool { return k != KindPage }

// Status is where a source stands. Articles and FAQs are drafts or published; pages are being
// fetched, ready or failed.
type Status string

// The statuses.
const (
	StatusDraft     Status = "draft"
	StatusPublished Status = "published"
	StatusFetching  Status = "fetching"
	StatusReady     Status = "ready"
	StatusFailed    Status = "failed"
)

// Live reports whether a source with s reaches agents' searches and the AI.
func (s Status) Live() bool { return s == StatusPublished || s == StatusReady }

// Why a page could not be fetched.
const (
	FailNotFound       = "not_found"
	FailForbidden      = "forbidden"
	FailTimeout        = "timeout"
	FailTooLarge       = "too_large"
	FailNotHTML        = "not_html"
	FailEmpty          = "empty"
	FailPrivateNetwork = "private_network"
	FailUnavailable    = "unavailable"
)

// Why the text of a PDF could not be taken (field "file" of a ValidationError).
const (
	PDFUnreadable   = "unreadable"
	PDFEncrypted    = "encrypted"
	PDFNoText       = "no_text"
	PDFTooLarge     = "too_large"
	PDFTooManyPages = "too_many_pages"
	PDFTooLong      = "too_long"
	PDFNotPDF       = "not_pdf"
)

// Limits of spec 0041 §5.
const (
	MaxArticleTitle = 200
	MaxQuestion     = 500
	MaxBody         = 100_000
	MaxAnswer       = 5_000
	MaxURL          = 2_000
	MaxPageBytes    = 2 << 20
	// MaxPDFBytes and MaxPDFPages bound an uploaded PDF; its text has the limit of an article.
	MaxPDFBytes = 10 << 20
	MaxPDFPages = 500
	MaxFileName = 255
	MaxSources  = 2_000
	MaxChunks   = 20_000
	// ChunkSize is the length a chunk aims for, Overlap how much of the previous one it repeats.
	ChunkSize = 1_200
	Overlap   = 150
	// MaxChunkLen bounds a chunk, title included (the column allows 4 000).
	MaxChunkLen = 3_000
	// ContextChunks and ContextChars bound what one AI call reads from the base.
	ContextChunks = 5
	ContextChars  = 6_000
)

// Source is an article, a FAQ (Title the question, Body the answer) or a web page (Body the
// text taken from it).
type Source struct {
	ID    uuid.UUID
	Kind  Kind
	Title string
	Body  string
	URL   string
	// FileName is the name of the uploaded PDF.
	FileName  string
	Status    Status
	Failure   string
	FetchedAt *time.Time
	Version   int32
	CreatedBy *uuid.UUID
	UpdatedBy *uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
	// Chunks and Embedded count its chunks and those embedded with the current model (lists).
	Chunks, Embedded int
	// Public says a published article or FAQ is shown in the help center (spec 0049), in
	// CategoryID, at Slug; PreviousSlug is the address it had before, which redirects.
	Public       bool
	CategoryID   *uuid.UUID
	Slug         string
	PreviousSlug string
}

// Errors of the module.
var (
	ErrNotFound        = errors.New("knowledge: not found")
	ErrVersionConflict = errors.New("knowledge: version conflict")
	ErrURLTaken        = errors.New("knowledge: url taken")
	ErrLimit           = errors.New("knowledge: limit reached")
	// ErrJobTenantMismatch is a job whose company is not the one of its metadata.
	ErrJobTenantMismatch = errors.New("knowledge: job tenant mismatch")
)

// FieldError is one invalid field.
type FieldError struct{ Field, Code string }

// ValidationError lists the invalid fields.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "knowledge: invalid fields" }

// Fields are what a person writes for a source. Publish says an article or FAQ goes live.
type Fields struct {
	Kind    Kind
	Title   string
	Body    string
	URL     string
	Publish bool
	// FileName is the name of a PDF; its Body is the text taken from it.
	FileName string
}

// Normalize checks f for a new source (or a change, when kind is the stored one) and returns it
// trimmed. A page takes only its URL: its title and text come from the page.
func (f Fields) Normalize() (Fields, error) {
	var bad []FieldError
	out := Fields{Kind: f.Kind, Publish: f.Publish}
	switch f.Kind {
	case KindArticle, KindFAQ:
		out.Title = strings.TrimSpace(f.Title)
		out.Body = strings.TrimRight(f.Body, " \t\r\n")
		maxTitle, maxBody := MaxArticleTitle, MaxBody
		if f.Kind == KindFAQ {
			maxTitle, maxBody = MaxQuestion, MaxAnswer
		}
		switch n := utf8.RuneCountInString(out.Title); {
		case n == 0:
			bad = append(bad, FieldError{"title", "required"})
		case n > maxTitle || hasControl(out.Title):
			bad = append(bad, FieldError{"title", "invalid"})
		}
		switch n := utf8.RuneCountInString(out.Body); {
		case strings.TrimSpace(out.Body) == "":
			bad = append(bad, FieldError{"body", "required"})
		case n > maxBody:
			bad = append(bad, FieldError{"body", "too_long"})
		}
	case KindPDF:
		out.Title = strings.TrimSpace(f.Title)
		out.Body = strings.TrimSpace(f.Body)
		out.FileName = strings.TrimSpace(f.FileName)
		switch n := utf8.RuneCountInString(out.FileName); {
		case n == 0 || n > MaxFileName || hasControl(out.FileName):
			bad = append(bad, FieldError{"file", "invalid"})
		}
		if out.Title == "" {
			out.Title = TitleOfFile(out.FileName)
		}
		if n := utf8.RuneCountInString(out.Title); n == 0 || n > MaxArticleTitle || hasControl(out.Title) {
			bad = append(bad, FieldError{"title", "invalid"})
		}
		switch n := utf8.RuneCountInString(out.Body); {
		case n == 0:
			bad = append(bad, FieldError{"file", PDFNoText})
		case n > MaxBody:
			bad = append(bad, FieldError{"file", PDFTooLong})
		}
	case KindPage:
		u, code := NormalizeURL(f.URL)
		if code != "" {
			bad = append(bad, FieldError{"url", code})
		}
		out.URL = u
	default:
		bad = append(bad, FieldError{"kind", "invalid"})
	}
	if len(bad) > 0 {
		return Fields{}, &ValidationError{Fields: bad}
	}
	return out, nil
}

// NormalizeURL checks the address of a page: http or https, a host, no user or password, and
// no fragment (the same page). The network checks come when it is fetched.
func NormalizeURL(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "required"
	}
	if len(raw) > MaxURL {
		return "", "invalid"
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return "", "invalid"
	}
	u.Fragment, u.RawFragment = "", ""
	u.Host = strings.ToLower(u.Host)
	return u.String(), ""
}

// TitleOfFile is the title a PDF gets from its file name: without the extension, with spaces
// for dashes and underscores, cut to the limit of a title.
func TitleOfFile(name string) string {
	t := strings.TrimSpace(name)
	if i := strings.LastIndex(t, "."); i > 0 && strings.EqualFold(t[i:], ".pdf") {
		t = t[:i]
	}
	t = strings.Join(strings.Fields(strings.NewReplacer("_", " ", "-", " ").Replace(t)), " ")
	if r := []rune(t); len(r) > MaxArticleTitle {
		t = strings.TrimSpace(string(r[:MaxArticleTitle]))
	}
	return t
}

// Initial is the status of a new source.
func (f Fields) Initial() Status {
	switch {
	case f.Kind == KindPage:
		return StatusFetching
	case f.Publish:
		return StatusPublished
	}
	return StatusDraft
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// Hash is the hash of a chunk's text: an embedding is kept only for the text it was made of.
func Hash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}
