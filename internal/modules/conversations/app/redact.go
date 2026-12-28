package app

import (
	"context"
	"slices"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Redactor hides sensitive data before a text is stored (spec 0066): in place, in the
// transaction of ctx, returning the kinds it found. An error means the text must not be stored.
type Redactor interface {
	Redact(ctx context.Context, plain []*string, html []*string) ([]string, error)
}

// UseRedactor sets the rules that hide sensitive data. Without one texts are stored as they come.
func (s *Service) UseRedactor(r Redactor) { s.d.Redactor = r }

// redact hides sensitive data in the text of a message and in its mail side (subject and
// HTML), in place.
func (s *Service) redact(ctx context.Context, body *string, email *domain.MessageEmail) ([]string, error) {
	if s.d.Redactor == nil {
		return nil, nil
	}
	plain := []*string{body}
	var html []*string
	if email != nil {
		plain = append(plain, &email.Subject)
		html = append(html, &email.HTML)
	}
	return s.d.Redactor.Redact(ctx, plain, html)
}

// redactMessage hides sensitive data in a message about to be inserted, its template values
// included, and adds what it found to m.Redactions.
func (s *Service) redactMessage(ctx context.Context, m *domain.Message, email *domain.MessageEmail) error {
	kinds, err := s.redact(ctx, &m.Body, email)
	if err != nil {
		return err
	}
	if s.d.Redactor != nil && len(m.TemplateVariables) > 0 {
		keys := make([]string, 0, len(m.TemplateVariables))
		for k := range m.TemplateVariables {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		vars := make(map[string]string, len(keys))
		ptrs := make([]*string, len(keys))
		for i, k := range keys {
			v := m.TemplateVariables[k]
			ptrs[i] = &v
		}
		k2, err := s.d.Redactor.Redact(ctx, ptrs, nil)
		if err != nil {
			return err
		}
		for i, k := range keys {
			vars[k] = *ptrs[i]
		}
		m.TemplateVariables = vars
		kinds = mergeKinds(kinds, k2)
	}
	m.Redactions = mergeKinds(m.Redactions, kinds)
	return nil
}

func mergeKinds(a, b []string) []string {
	out := slices.Clone(a)
	for _, k := range b {
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}
