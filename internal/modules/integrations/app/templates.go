package app

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

// TemplateCacheTTL is how long a page or a template read from the provider is reused
// (spec 0020 §5.3): the composer opens the catalogue often, and the provider limits calls.
const TemplateCacheTTL = 5 * time.Minute

// Cache keeps short-lived copies of what providers answer. Misses and failures are not
// errors: the caller asks the provider again. Keys hold the company, so one company never
// reads another's entries.
type Cache interface {
	Get(ctx context.Context, key string) ([]byte, bool)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration)
}

// Templates returns one page of the approved templates of an active connection of the
// company in ctx. ctx must have no transaction: the provider is called with none open.
//
// Errors: domain.ErrNotFound when the connection is not active; domain.ErrUnsupported;
// domain.ErrCredentialsInvalid (also when the provider rejects them now, which is then
// recorded); domain.ErrUnavailable; a *domain.ValidationError for a cursor the provider
// cannot take.
func (s *Service) Templates(ctx context.Context, id uuid.UUID, cursor string) (domain.TemplatePage, error) {
	src, snd, err := s.templateSource(ctx, id)
	if err != nil {
		return domain.TemplatePage{}, err
	}
	key := templateKey(snd, "page", cursor)
	var page domain.TemplatePage
	if s.cached(ctx, key, &page) {
		return page, nil
	}
	err = s.callTemplates(ctx, snd, func(ctx context.Context, a domain.Account) error {
		var err error
		page, err = src.Templates(ctx, a, cursor)
		return err
	})
	if err != nil {
		return domain.TemplatePage{}, err
	}
	s.store(ctx, key, page)
	return page, nil
}

// Template returns the approved template with that name and language. Same errors as
// Templates, plus domain.ErrTemplateNotFound.
func (s *Service) Template(ctx context.Context, id uuid.UUID, name, language string) (domain.Template, error) {
	src, snd, err := s.templateSource(ctx, id)
	if err != nil {
		return domain.Template{}, err
	}
	key := templateKey(snd, "one", name+":"+language)
	var t domain.Template
	if s.cached(ctx, key, &t) {
		return t, nil
	}
	err = s.callTemplates(ctx, snd, func(ctx context.Context, a domain.Account) error {
		var err error
		t, err = src.Template(ctx, a, name, language)
		return err
	})
	if err != nil {
		return domain.Template{}, err
	}
	s.store(ctx, key, t)
	return t, nil
}

// templateSource reads the connection and its credentials in a short transaction of their
// own and checks that the provider has templates and the credentials are usable.
func (s *Service) templateSource(ctx context.Context, id uuid.UUID) (domain.TemplateSource, Sending, error) {
	var src domain.TemplateSource
	snd, err := s.sending(ctx, id, func(c domain.Connection) error {
		p, ok := s.d.Registry.Lookup(c.Provider)
		if !ok {
			return domain.ErrUnsupported
		}
		src, ok = p.(domain.TemplateSource)
		if !ok || !domain.CapabilitiesOf(p).Templates {
			return domain.ErrUnsupported
		}
		return nil
	})
	if err != nil {
		return nil, Sending{}, err
	}
	if snd.Connection.CredentialsState == domain.CredentialsInvalid {
		return nil, Sending{}, domain.ErrCredentialsInvalid
	}
	return src, snd, nil
}

// callTemplates runs one call to the provider with a time limit and turns its errors into
// the ones of Templates. A rejection of the credentials is recorded against the version
// read, exactly as a rejected send is.
func (s *Service) callTemplates(ctx context.Context, snd Sending, call func(context.Context, domain.Account) error) error {
	cctx, cancel := context.WithTimeout(ctx, VerifyTimeout)
	defer cancel()
	c := snd.Connection
	err := call(cctx, domain.Account{ExternalID: c.ExternalID, Config: c.Config, Credentials: snd.Credentials})
	var ve *domain.ValidationError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrTemplateNotFound), errors.As(err, &ve):
		return err
	case errors.Is(err, domain.ErrRejected):
		if _, merr := s.MarkCredentialsInvalid(ctx, c.ID, c.CredentialsVersion); merr != nil {
			return merr
		}
		return domain.ErrCredentialsInvalid
	}
	return domain.ErrUnavailable
}

// templateKey names a cache entry. It starts with the company, as every key of one
// company does (spec 0005 §5.5), and holds the credentials version, so new credentials
// never read what the old ones were shown.
func templateKey(snd Sending, kind, rest string) string {
	c := snd.Connection
	return "t:" + c.TenantID.String() + ":integrations:templates:" + c.ID.String() + ":" +
		strconv.Itoa(int(c.CredentialsVersion)) + ":" + kind + ":" + rest
}

func (s *Service) cached(ctx context.Context, key string, out any) bool {
	if s.d.Cache == nil {
		return false
	}
	b, ok := s.d.Cache.Get(ctx, key)
	return ok && json.Unmarshal(b, out) == nil
}

func (s *Service) store(ctx context.Context, key string, v any) {
	if s.d.Cache == nil {
		return
	}
	if b, err := json.Marshal(v); err == nil {
		s.d.Cache.Set(ctx, key, b, TemplateCacheTTL)
	}
}
