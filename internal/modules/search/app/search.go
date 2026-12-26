package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/search/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// MessageResult is a message with the part of its text to show.
type MessageResult struct {
	MessageHit
	Snippet domain.Snippet
}

// MessagePage is a page of messages; Next is "" on the last one.
type MessagePage struct {
	Items []MessageResult
	Next  string
}

// ConversationPage is a page of conversations; Next is "" on the last one.
type ConversationPage struct {
	Items []ConversationHit
	Next  string
}

// ContactPage is a page of contacts; Next is "" on the last one.
type ContactPage struct {
	Items []ContactHit
	Next  string
}

// Section is one kind of result of Overview: its page, or the error that kept it from
// coming (the others still come, §4).
type Section[P any] struct {
	Page P
	Err  error
}

// Overview is the first results of each kind asked for. A kind not asked for is nil.
type Overview struct {
	Conversations *Section[ConversationPage]
	Messages      *Section[MessagePage]
	Contacts      *Section[ContactPage]
}

// Messages searches messages.
func (s *Service) Messages(ctx context.Context, text string, f domain.Filters, cursor string, limit int) (MessagePage, error) {
	a, q, err := s.begin(ctx, text, s.d.Auth.Conversations)
	if err != nil {
		return MessagePage{}, err
	}
	if err := f.Validate(); err != nil {
		return MessagePage{}, err
	}
	after, err := decode[MessageCursor](cursor)
	if err != nil {
		return MessagePage{}, err
	}
	return s.messages(ctx, a, q, f, after, pageSize(limit, domain.MaxPageSize))
}

// Conversations searches conversations: the exact number first on the first page.
func (s *Service) Conversations(ctx context.Context, text string, f domain.Filters, cursor string, limit int) (ConversationPage, error) {
	a, q, err := s.begin(ctx, text, s.d.Auth.Conversations)
	if err != nil {
		return ConversationPage{}, err
	}
	if err := f.Validate(); err != nil {
		return ConversationPage{}, err
	}
	after, err := decode[MessageCursor](cursor)
	if err != nil {
		return ConversationPage{}, err
	}
	return s.conversations(ctx, a, q, f, after, pageSize(limit, domain.MaxPageSize))
}

// Contacts searches contacts: exact email or phone first on the first page.
func (s *Service) Contacts(ctx context.Context, text, cursor string, limit int) (ContactPage, error) {
	a, q, err := s.begin(ctx, text, s.d.Auth.Contacts)
	if err != nil {
		return ContactPage{}, err
	}
	after, err := decode[ContactCursor](cursor)
	if err != nil {
		return ContactPage{}, err
	}
	return s.contacts(ctx, a, q, after, pageSize(limit, domain.MaxPageSize))
}

// Overview returns the first results of each kind at once, each in its own transaction so
// that one kind that runs out of time does not take the others with it.
func (s *Service) Overview(ctx context.Context, text string, kinds []domain.Kind, limit int) (Overview, error) {
	a, q, err := s.begin(ctx, text, s.d.Auth.Conversations)
	if err != nil {
		return Overview{}, err
	}
	if len(kinds) == 0 {
		kinds = []domain.Kind{domain.KindConversations, domain.KindMessages, domain.KindContacts}
	}
	limit = pageSize(limit, domain.PreviewSize)
	var out Overview
	var wg sync.WaitGroup
	if slices.Contains(kinds, domain.KindConversations) {
		out.Conversations = &Section[ConversationPage]{}
		wg.Go(func() {
			out.Conversations.Page, out.Conversations.Err = s.conversations(ctx, a, q, domain.Filters{}, nil, limit)
		})
	}
	if slices.Contains(kinds, domain.KindMessages) {
		out.Messages = &Section[MessagePage]{}
		wg.Go(func() {
			out.Messages.Page, out.Messages.Err = s.messages(ctx, a, q, domain.Filters{}, nil, limit)
		})
	}
	if slices.Contains(kinds, domain.KindContacts) {
		out.Contacts = &Section[ContactPage]{}
		if _, err := s.d.Auth.Contacts(ctx); err != nil {
			out.Contacts.Err = domain.ErrForbidden
		} else {
			wg.Go(func() { out.Contacts.Page, out.Contacts.Err = s.contacts(ctx, a, q, nil, limit) })
		}
	}
	wg.Wait()
	return out, nil
}

// begin authorizes, spends one search of the person's rate and reads the text.
func (s *Service) begin(ctx context.Context, text string, auth func(context.Context) (Actor, error)) (Actor, domain.Query, error) {
	a, err := auth(ctx)
	if err != nil {
		return Actor{}, domain.Query{}, err
	}
	q, err := domain.Parse(text)
	if err != nil {
		return Actor{}, domain.Query{}, err
	}
	if s.d.Limiter != nil {
		if ok, retry := s.d.Limiter.Allow(ctx, PolicySearch, a.UserID.String()); !ok {
			return Actor{}, domain.Query{}, &domain.RateLimitedError{RetryAfter: retry}
		}
	}
	return a, q, nil
}

// read runs fn in a read transaction of the person's company with the time limit set and
// the inboxes they may see (narrowed to the ones asked for, if any).
func (s *Service) read(ctx context.Context, a Actor, kind domain.Kind, asked []uuid.UUID, fn func(ctx context.Context, inboxes []uuid.UUID) error) error {
	start := time.Now()
	err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		if err := s.d.Repo.SetTimeout(ctx, s.d.Timeout); err != nil {
			return err
		}
		inboxes, err := s.d.Inboxes.VisibleIDs(ctx, a.UserID, a.Admin)
		if err != nil {
			return err
		}
		if len(asked) > 0 {
			// An inbox the person may not see is ignored as if it did not exist (§5.4).
			inboxes = slices.DeleteFunc(inboxes, func(id uuid.UUID) bool { return !slices.Contains(asked, id) })
		}
		return fn(ctx, inboxes)
	})
	record(ctx, kind, err, time.Since(start))
	if errors.Is(err, domain.ErrTimeout) {
		s.d.Logger.WarnContext(ctx, "search timed out", "kind", string(kind), "took", time.Since(start))
	}
	return err
}

func (s *Service) messages(ctx context.Context, a Actor, q domain.Query, f domain.Filters, after *MessageCursor, limit int) (MessagePage, error) {
	if q.TSQuery == "" {
		return MessagePage{}, nil // no word to look for (only signs)
	}
	var page MessagePage
	err := s.read(ctx, a, domain.KindMessages, f.Inboxes, func(ctx context.Context, inboxes []uuid.UUID) error {
		hits, err := s.d.Repo.Messages(ctx, a.TenantID, inboxes, ScopeOf(a), q, f, after, limit+1)
		if err != nil {
			return err
		}
		if len(hits) > limit {
			hits = hits[:limit]
			last := hits[limit-1]
			page.Next = encode(MessageCursor{At: last.CreatedAt, ID: last.ID})
		}
		page.Items = make([]MessageResult, len(hits))
		for i, h := range hits {
			page.Items[i] = MessageResult{MessageHit: h, Snippet: domain.MakeSnippet(h.Body, q.Terms)}
		}
		return nil
	})
	return page, err
}

func (s *Service) conversations(ctx context.Context, a Actor, q domain.Query, f domain.Filters, after *MessageCursor, limit int) (ConversationPage, error) {
	var page ConversationPage
	err := s.read(ctx, a, domain.KindConversations, f.Inboxes, func(ctx context.Context, inboxes []uuid.UUID) error {
		scope := ScopeOf(a)
		if scope.Kind == "participating" {
			wrote, err := s.d.Repo.WroteIn(ctx, a.TenantID, a.UserID)
			if err != nil {
				return err
			}
			scope.WroteIn = wrote
		}
		var exclude *uuid.UUID
		if q.Number != nil {
			exact, err := s.d.Repo.ConversationByNumber(ctx, a.TenantID, *q.Number, inboxes, scope)
			if err != nil {
				return err
			}
			if exact != nil {
				exclude = &exact.ID
				if after == nil && matches(*exact, f) {
					page.Items = append(page.Items, *exact)
				}
			}
		}
		hits, err := s.d.Repo.Conversations(ctx, a.TenantID, inboxes, scope, q, f, exclude, after, limit+1-len(page.Items))
		if err != nil {
			return err
		}
		page.Items = append(page.Items, hits...)
		if len(page.Items) > limit {
			page.Items = page.Items[:limit]
			last := page.Items[limit-1]
			page.Next = encode(MessageCursor{At: last.LastActivityAt, ID: last.ID})
		}
		return nil
	})
	return page, err
}

// matches applies to the exact conversation the filters the query applies to the others.
func matches(c ConversationHit, f domain.Filters) bool {
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, c.Status) {
		return false
	}
	if f.Since != nil && c.LastActivityAt.Before(*f.Since) {
		return false
	}
	return f.Until == nil || c.LastActivityAt.Before(*f.Until)
}

func (s *Service) contacts(ctx context.Context, a Actor, q domain.Query, after *ContactCursor, limit int) (ContactPage, error) {
	var page ContactPage
	err := s.read(ctx, a, domain.KindContacts, nil, func(ctx context.Context, inboxes []uuid.UUID) error {
		var exclude []uuid.UUID
		if q.Email != "" || q.E164 != "" {
			exact, err := s.d.Repo.ContactsExact(ctx, a.TenantID, inboxes, q.Email, q.E164)
			if err != nil {
				return err
			}
			for _, c := range exact {
				exclude = append(exclude, c.ID)
			}
			if after == nil {
				page.Items = append(page.Items, exact...)
			}
		}
		hits, err := s.d.Repo.Contacts(ctx, a.TenantID, inboxes, q, exclude, after, max(1, limit+1-len(page.Items)))
		if err != nil {
			return err
		}
		page.Items = append(page.Items, hits...)
		if len(page.Items) > limit {
			page.Items = page.Items[:limit]
			// The cursor comes from the last row of the keyset query; pinned exact matches
			// are never past it.
			page.Next = encode(page.Items[limit-1].Cursor)
		}
		return nil
	})
	return page, err
}

func pageSize(limit, maxSize int) int {
	if limit <= 0 {
		return min(domain.PageSize, maxSize)
	}
	return min(limit, maxSize)
}

func encode[T any](c T) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decode[T any](s string) (*T, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, domain.ErrInvalidCursor
	}
	var c T
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, domain.ErrInvalidCursor
	}
	return &c, nil
}
