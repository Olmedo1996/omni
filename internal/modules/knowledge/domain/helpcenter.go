package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Limits of the help center (spec 0049 §5 and §8).
const (
	MaxCenterName    = 80
	MaxWelcome       = 300
	MaxWebsiteURL    = 500
	MaxCategoryName  = 80
	MaxCategoryDesc  = 300
	MaxCategories    = 100
	MaxLogoBytes     = 512 << 10
	MaxSourceSlug    = 120
	MaxCategorySlug  = 80
	DefaultColor     = "#2563eb"
	RedirectDays     = 90
	StatsDays        = 30
	StatsKeptMonths  = 13
	PublicSearchSize = 10
	// MaxPublicQuery bounds what a visitor types in the search box.
	MaxPublicQuery = 200
)

// Errors of the help center.
var (
	// ErrSlugTaken is a help center, category or article address another one already has.
	ErrSlugTaken = errors.New("knowledge: slug taken")
	// ErrNotPublishable is a source that cannot be public: a page, a PDF, or not published.
	ErrNotPublishable = errors.New("knowledge: not publishable")
)

// HelpCenter is the public help center of a company.
type HelpCenter struct {
	Enabled     bool
	Slug        string
	Name        string
	Welcome     string
	Color       string
	WebsiteURL  string
	ChatInboxID *uuid.UUID
	NoIndex     bool
	// LogoType is the type of the logo, empty without one.
	LogoType  string
	Version   int32
	UpdatedBy *uuid.UUID
	UpdatedAt time.Time
	// Stored says the row exists; a company that never saved its center has defaults.
	Stored bool
}

// Reserved are addresses no help center may take: they read as parts of the product.
var Reserved = map[string]bool{"api": true, "admin": true, "static": true, "assets": true, "widget": true, "help": true, "www": true}

var (
	centerSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)
	itemSlug   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)
	colorRe    = regexp.MustCompile(`^#[0-9a-f]{6}$`)
)

// Normalize checks the settings a person saves and returns them trimmed.
func (h HelpCenter) Normalize() (HelpCenter, error) {
	var bad []FieldError
	out := h
	out.Slug = strings.ToLower(strings.TrimSpace(h.Slug))
	switch {
	case out.Slug == "":
		bad = append(bad, FieldError{"slug", "required"})
	case !centerSlug.MatchString(out.Slug) || strings.Contains(out.Slug, "--"):
		bad = append(bad, FieldError{"slug", "invalid"})
	case Reserved[out.Slug]:
		bad = append(bad, FieldError{"slug", "reserved"})
	}
	out.Name = strings.TrimSpace(h.Name)
	if n := utf8.RuneCountInString(out.Name); n == 0 {
		bad = append(bad, FieldError{"name", "required"})
	} else if n > MaxCenterName || hasControl(out.Name) {
		bad = append(bad, FieldError{"name", "invalid"})
	}
	out.Welcome = strings.TrimSpace(h.Welcome)
	if utf8.RuneCountInString(out.Welcome) > MaxWelcome || hasControl(out.Welcome) {
		bad = append(bad, FieldError{"welcome", "invalid"})
	}
	out.Color = strings.ToLower(strings.TrimSpace(h.Color))
	if out.Color == "" {
		out.Color = DefaultColor
	}
	if !colorRe.MatchString(out.Color) {
		bad = append(bad, FieldError{"color", "invalid"})
	}
	out.WebsiteURL = strings.TrimSpace(h.WebsiteURL)
	if out.WebsiteURL != "" {
		u, err := url.Parse(out.WebsiteURL)
		if err != nil || len(out.WebsiteURL) > MaxWebsiteURL || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
			bad = append(bad, FieldError{"website_url", "invalid"})
		}
	}
	if len(bad) > 0 {
		return HelpCenter{}, &ValidationError{Fields: bad}
	}
	return out, nil
}

// DefaultCenterSlug is the address offered to a company that has none: its name as a slug.
func DefaultCenterSlug(company string) string {
	s := Slugify(company, 40)
	if len(s) < 3 || Reserved[s] {
		s = strings.Trim(s+"-ayuda", "-")
	}
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	return s
}

// LogoTypes are the image types a logo may have.
var LogoTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true}

// Category groups articles and FAQs in the help center (one level).
type Category struct {
	ID          uuid.UUID
	Name        string
	Slug        string
	Description string
	Position    int32
	Version     int32
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// Sources counts its articles and FAQs (lists).
	Sources int
}

// Normalize checks a category and returns it trimmed; an empty slug comes from the name.
func (c Category) Normalize() (Category, error) {
	var bad []FieldError
	out := c
	out.Name = strings.TrimSpace(c.Name)
	if n := utf8.RuneCountInString(out.Name); n == 0 {
		bad = append(bad, FieldError{"name", "required"})
	} else if n > MaxCategoryName || hasControl(out.Name) {
		bad = append(bad, FieldError{"name", "invalid"})
	}
	out.Description = strings.TrimSpace(c.Description)
	if utf8.RuneCountInString(out.Description) > MaxCategoryDesc || hasControl(out.Description) {
		bad = append(bad, FieldError{"description", "invalid"})
	}
	out.Slug = strings.TrimSpace(c.Slug)
	if out.Slug == "" {
		out.Slug = Slugify(out.Name, MaxCategorySlug)
		if out.Slug == "" {
			out.Slug = "categoria"
		}
	} else if code := CheckSlug(out.Slug, MaxCategorySlug); code != "" {
		bad = append(bad, FieldError{"slug", code})
	}
	if len(bad) > 0 {
		return Category{}, &ValidationError{Fields: bad}
	}
	return out, nil
}

// CheckSlug says what is wrong with the address of a category or an article, "" when nothing.
func CheckSlug(s string, maxLen int) string {
	if s == "" {
		return "required"
	}
	if len(s) > maxLen || !itemSlug.MatchString(s) || strings.Contains(s, "--") {
		return "invalid"
	}
	return ""
}

var stripMarks = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// Slugify turns a title into an address: lower case letters and digits without accents, words
// joined by dashes, cut at a word under maxLen.
func Slugify(title string, maxLen int) string {
	plain, _, err := transform.String(stripMarks, title)
	if err != nil {
		plain = title
	}
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(plain) {
		switch {
		case r == 'ñ':
			r = 'n'
			fallthrough
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		default:
			dash = true
		}
	}
	s := b.String()
	if len(s) > maxLen {
		s = s[:maxLen]
		if i := strings.LastIndexByte(s, '-'); i > maxLen/2 {
			s = s[:i]
		}
		s = strings.Trim(s, "-")
	}
	return s
}

// WithSuffix is slug with "-n", kept under maxLen, for the n-th address that collides.
func WithSuffix(slug string, n, maxLen int) string {
	suffix := "-" + strconv.Itoa(n)
	if len(slug)+len(suffix) > maxLen {
		slug = strings.TrimRight(slug[:maxLen-len(suffix)], "-")
	}
	return slug + suffix
}

// Publishable reports whether a source of kind and status may be shown in the help center.
func Publishable(k Kind, s Status) bool {
	return (k == KindArticle || k == KindFAQ) && s == StatusPublished
}

// Stats are the views and votes of an article over some days.
type Stats struct {
	Views, Yes, No int
	// Days are the views of each day, oldest first.
	Days []DayStat
}

// DayStat is one day of an article's stats.
type DayStat struct {
	Day   time.Time
	Views int
}

// Helpful is the share of "yes" votes, 0..100, and whether there are votes at all.
func (s Stats) Helpful() (int, bool) {
	total := s.Yes + s.No
	if total == 0 {
		return 0, false
	}
	return (s.Yes*100 + total/2) / total, true
}

// Reader is who reads an article on a day, without saying who: an HMAC of the address and the
// browser under a key of the installation and the day (§5). The same visitor is another reader
// the next day, and the stored value cannot be turned back into an address without the key.
func Reader(key []byte, day time.Time, ip, userAgent string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("omni.help.reader\x00"))
	m.Write([]byte(day.UTC().Format(time.DateOnly)))
	m.Write([]byte{0})
	m.Write([]byte(ip))
	m.Write([]byte{0})
	m.Write([]byte(userAgent))
	return m.Sum(nil)[:16]
}

// botMarks are parts of the user agent of crawlers, link previews and scripts.
var botMarks = []string{
	"bot", "crawl", "spider", "slurp", "preview", "facebookexternalhit", "embedly", "curl", "wget",
	"python-requests", "go-http-client", "headless", "lighthouse", "pingdom", "uptime", "monitor",
}

// IsBot reports whether a user agent is a crawler or a script, whose reads do not count.
func IsBot(userAgent string) bool {
	ua := strings.ToLower(userAgent)
	if strings.TrimSpace(ua) == "" {
		return true
	}
	for _, m := range botMarks {
		if strings.Contains(ua, m) {
			return true
		}
	}
	return false
}

// Vote is a reader's answer to «¿Te sirvió?».
type Vote int16

// The votes.
const (
	VoteNo  Vote = -1
	VoteYes Vote = 1
)

// ParseVote reads "yes" or "no".
func ParseVote(s string) (Vote, bool) {
	switch s {
	case "yes":
		return VoteYes, true
	case "no":
		return VoteNo, true
	}
	return 0, false
}

// ImageType is the type of a logo told by its first bytes: PNG, JPEG or WebP, "" otherwise.
func ImageType(b []byte) string {
	switch {
	case len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	case len(b) >= 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff:
		return "image/jpeg"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}
