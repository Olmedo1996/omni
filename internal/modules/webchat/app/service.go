package app

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Limits of the public calls.
const (
	// PageSize is how many messages a page of the conversation holds.
	PageSize = 30
	// MaxAgents is the most people the widget shows as able to answer (spec 0028 §5).
	MaxAgents = 5
	// StaleAfter is how long an expired or revoked visitor is kept (spec 0028 §8).
	StaleAfter = 30 * 24 * time.Hour
	// OnlineFor is how long the widget counts as open after the last presence beat.
	OnlineFor = 2 * time.Minute
	// NoticeEvery is the least time between two email notices of a conversation.
	NoticeEvery = 30 * time.Minute
)

// IDs makes new ids.
type IDs interface{ New() uuid.UUID }

// Deps are what the service needs.
type Deps struct {
	Tx            Tx
	Repo          Repository
	Connections   Connections
	Inboxes       Inboxes
	Agents        Agents
	Contacts      Contacts
	Conversations Conversations
	Typing        Typing
	// Files, when set, lets visitors attach files (spec 0029).
	Files Files
	Admin Admin
	Panel Panel
	// Notices and Mailer, when set, send the email notice of spec 0028 P7.
	Notices NoticeQueue
	Mailer  Mailer
	// Surveys, when set, shows satisfaction surveys as a card in the chat (spec 0079).
	Surveys Surveys
	Clock   clock.Clock
	IDs     IDs
	Random  io.Reader
	Logger  *slog.Logger
}

// Service runs the use cases of the widget.
type Service struct{ d Deps }

// UseSurveys connects the satisfaction surveys (spec 0079).
func (s *Service) UseSurveys(v Surveys) { s.d.Surveys = v }

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Random == nil {
		d.Random = rand.Reader
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d}
}

// Caller is who makes a public call: the public key of the widget, the page the request
// comes from and, after the session, the visitor token.
type Caller struct {
	Key    string
	Origin string
	Token  string
}

// scope is a call that passed the checks: the widget, its inbox and settings, and the
// visitor (locked) when the call carried a token.
type scope struct {
	widget   Widget
	inbox    Inbox
	settings domain.Settings
	visitor  domain.Visitor
}

// open resolves the key outside any transaction, then runs fn in the company of the
// widget with the inbox and settings read and the origin checked.
func (s *Service) open(ctx context.Context, key, origin string, fn func(ctx context.Context, sc *scope) error) error {
	w, err := s.d.Connections.ByKey(ctx, key)
	if err != nil {
		return err
	}
	ctx = ptenancy.WithTenantID(ctx, w.TenantID)
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		in, err := s.d.Inboxes.ByConnection(ctx, w.ConnectionID)
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrDisabled
		}
		if err != nil {
			return err
		}
		if in.Archived {
			return domain.ErrDisabled
		}
		st, err := s.d.Repo.Widget(ctx, w.ConnectionID)
		if err != nil {
			return err
		}
		if !domain.AllowedOrigin(st.AllowedDomains, origin) {
			return domain.ErrOriginNotAllowed
		}
		return fn(ctx, &scope{widget: w, inbox: in, settings: st})
	})
}

// visit is open for a call made from the widget frame: the token must be a live visitor of
// this widget whose site is still allowed. The frame's own origin is checked by the HTTP
// layer; here the origin that counts is the site the visitor's session was opened on.
func (s *Service) visit(ctx context.Context, c Caller, fn func(ctx context.Context, sc *scope) error) error {
	tok, err := domain.ParseVisitorToken(c.Token)
	if err != nil {
		return domain.ErrBadKey
	}
	w, err := s.d.Connections.ByKey(ctx, c.Key)
	if err != nil {
		return err
	}
	if w.TenantID != tok.Tenant {
		return domain.ErrBadKey
	}
	ctx = ptenancy.WithTenantID(ctx, w.TenantID)
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		v, err := s.d.Repo.VisitorByToken(ctx, tok.Hash, s.d.Clock.Now())
		if errors.Is(err, domain.ErrNotFound) || (err == nil && v.ConnectionID != w.ConnectionID) {
			return domain.ErrBadKey
		}
		if err != nil {
			return err
		}
		in, err := s.d.Inboxes.ByConnection(ctx, w.ConnectionID)
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrDisabled
		}
		if err != nil {
			return err
		}
		if in.Archived {
			return domain.ErrDisabled
		}
		st, err := s.d.Repo.Widget(ctx, w.ConnectionID)
		if err != nil {
			return err
		}
		if !domain.AllowedOrigin(st.AllowedDomains, v.Origin) {
			return domain.ErrOriginNotAllowed
		}
		return fn(ctx, &scope{widget: w, inbox: in, settings: st, visitor: v})
	})
}

// requireIdentity refuses the calls that need a verified visitor when the widget asks for one.
func (sc *scope) requireIdentity() error {
	if sc.settings.HMACRequired && !sc.visitor.Verified() {
		return domain.ErrIdentityRequired
	}
	return nil
}

// ensureContact gives the visitor a contact (an anonymous identity) when it has none yet.
func (s *Service) ensureContact(ctx context.Context, sc *scope) (Contact, error) {
	if sc.visitor.ContactID != nil {
		return s.d.Contacts.Get(ctx, *sc.visitor.ContactID)
	}
	c, err := s.d.Contacts.Resolve(ctx, sc.widget.ConnectionID, domain.AnonymousExternalID(sc.visitor.ID))
	if err != nil {
		return Contact{}, err
	}
	v, err := s.d.Repo.SetVisitorContact(ctx, sc.visitor.ID, c.ID, nil)
	if err != nil {
		return Contact{}, err
	}
	sc.visitor = v
	return c, nil
}

// cleanText trims a visitor's message and checks its length.
func cleanText(body string) (string, error) {
	b := strings.TrimSpace(body)
	if b == "" {
		return "", &domain.ValidationError{Fields: []domain.FieldError{{Field: "body", Code: domain.CodeInvalid}}}
	}
	return cleanOptional(b)
}

// cleanOptional is cleanText for a message with files, whose text may be empty.
func cleanOptional(body string) (string, error) {
	b := strings.TrimSpace(body)
	if !utf8.ValidString(b) || utf8.RuneCountInString(b) > domain.MaxText {
		return "", &domain.ValidationError{Fields: []domain.FieldError{{Field: "body", Code: domain.CodeInvalid}}}
	}
	return b, nil
}

// clip cuts a value the browser sent to at most n bytes on a rune boundary.
func clip(v string, n int) string {
	v = strings.TrimSpace(v)
	if len(v) <= n {
		return v
	}
	for n > 0 && !utf8.RuneStart(v[n]) {
		n--
	}
	return v[:n]
}

func cleanMeta(m domain.Meta) domain.Meta {
	return domain.Meta{PageURL: clip(m.PageURL, 2048), Locale: clip(m.Locale, 16), Browser: clip(m.Browser, 64)}
}
