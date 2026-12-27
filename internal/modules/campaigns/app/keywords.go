package app

import (
	"context"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/campaigns/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// ConsentFromKeyword is the source of a consent changed by a word of the customer.
const ConsentFromKeyword = "keyword"

// Keywords returns the company's opt-out and opt-in words.
func (s *Service) Keywords(ctx context.Context) (domain.Keywords, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return domain.Keywords{}, err
	}
	var out domain.Keywords
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.Keywords(ctx)
		return err
	})
	return out, err
}

// SaveKeywords changes the company's words at the version read (0 before the first save).
func (s *Service) SaveKeywords(ctx context.Context, k domain.Keywords, version int) (domain.Keywords, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return domain.Keywords{}, err
	}
	k = k.Normalize()
	if err := k.Validate(); err != nil {
		return domain.Keywords{}, err
	}
	var out domain.Keywords
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.SaveKeywords(ctx, k, version, s.now())
		return err
	})
	return out, err
}

// Heard is called in the transaction of every message a contact writes: a whole message that
// is an opt-out or opt-in word changes the contact's consent, and queues the company's reply
// when it has one.
func (s *Service) Heard(ctx context.Context, conversation, contact, message uuid.UUID, body string) error {
	// Most messages are longer than any word: no read for them.
	if utf8.RuneCountInString(body) > domain.MaxKeywordLen+8 {
		return nil
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	k, err := s.d.Repo.Keywords(ctx)
	if err != nil {
		return err
	}
	status := k.Match(body)
	if status == "" {
		return nil
	}
	changed, err := s.d.Contacts.SystemConsent(ctx, contact, status, ConsentFromKeyword)
	if err != nil || !changed {
		return err
	}
	keywords.Add(ctx, 1, statusAttr(status))
	if reply(k, status) == "" {
		return nil
	}
	return s.d.Enqueuer.EnqueueReply(ctx, tenant, conversation, message, status)
}

func reply(k domain.Keywords, status string) string {
	if status == "revoked" {
		return k.OptOutReply
	}
	return k.OptInReply
}

// Reply is the job that answers an opt-out or opt-in word with the company's text, read when
// it runs; a retry finds the message by its client id.
func (s *Service) Reply(ctx context.Context, tenant, conversation, message uuid.UUID, status string) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return domain.ErrJobTenantMismatch
	}
	var text string
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		k, err := s.d.Repo.Keywords(ctx)
		text = reply(k, status)
		return err
	}); err != nil || text == "" {
		return err
	}
	_, _, err := s.d.Conversations.Reply(ctx, conversation, text, "consent:"+message.String())
	return err
}
