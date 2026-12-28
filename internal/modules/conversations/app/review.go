package app

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// RedactFunc hides sensitive data in the texts and HTML in place with rules already read, and
// returns the kinds it found (spec 0066 §4.6). It reads nothing, so it never fails.
type RedactFunc func(plain []*string, html []*string) []string

// ReviewPage is one batch of the history review: the last id read (nil when nothing was left),
// how many rows were read and how many changed.
type ReviewPage struct {
	Last             *uuid.UUID
	Scanned, Changed int
}

// ReviewRows is what a batch of the review reads: the messages with their earlier texts and
// their mail subject and HTML.
type ReviewRows struct {
	Messages []domain.Message
	Versions map[uuid.UUID][]domain.Version
	Emails   map[uuid.UUID]ReviewEmail
}

// ReviewEmail is the part of a mail the review reads.
type ReviewEmail struct {
	Subject string
	HTML    *string
}

// ReviewMessages hides, with redact, what the rules find in the next limit messages after
// after, their earlier texts and their mail subject and HTML (spec 0066 §4.6). It runs in the
// transaction of ctx, which holds the rows until it commits; a changed message is announced like
// an edit.
func (s *Service) ReviewMessages(ctx context.Context, after *uuid.UUID, limit int, redact RedactFunc) (ReviewPage, error) {
	rows, err := s.d.Messages.ReviewRows(ctx, after, limit)
	if err != nil || len(rows.Messages) == 0 {
		return ReviewPage{}, err
	}
	page := ReviewPage{Scanned: len(rows.Messages)}
	last := rows.Messages[len(rows.Messages)-1].ID
	page.Last = &last
	now := s.d.Clock.Now()
	convs := map[uuid.UUID]domain.Conversation{}
	for _, m := range rows.Messages {
		body := m.Body
		kinds := redact([]*string{&body}, nil)
		changed := body != m.Body
		for _, v := range rows.Versions[m.ID] {
			vb := v.Body
			kinds = mergeKinds(kinds, redact([]*string{&vb}, nil))
			if vb != v.Body {
				if err := s.d.Messages.SetReviewedVersion(ctx, v.ID, vb); err != nil {
					return ReviewPage{}, err
				}
				changed = true
			}
		}
		if e, ok := rows.Emails[m.ID]; ok {
			subject, html := e.Subject, ""
			if e.HTML != nil {
				html = *e.HTML
			}
			newSubject, newHTML := subject, html
			kinds = mergeKinds(kinds, redact([]*string{&newSubject}, []*string{&newHTML}))
			if newSubject != subject || newHTML != html {
				out := &newHTML
				if e.HTML == nil {
					out = nil
				}
				if err := s.d.Messages.SetReviewedEmail(ctx, m.ID, newSubject, out); err != nil {
					return ReviewPage{}, err
				}
				changed = true
			}
		}
		all := mergeKinds(m.Redactions, kinds)
		if !changed && slices.Equal(all, m.Redactions) {
			continue
		}
		out, err := s.d.Messages.SetReviewed(ctx, m.ID, body, all, now)
		if err != nil {
			return ReviewPage{}, err
		}
		if !changed {
			continue
		}
		page.Changed++
		c, ok := convs[m.ConversationID]
		if !ok {
			if c, err = s.d.Repo.Get(ctx, m.ConversationID); err != nil {
				return ReviewPage{}, err
			}
			convs[m.ConversationID] = c
		}
		if err := s.publishChange(ctx, WebhookMessageUpdated, c, out); err != nil {
			return ReviewPage{}, err
		}
		if err := s.lastMessageChanged(ctx, c, out); err != nil {
			return ReviewPage{}, err
		}
		if err := s.announce(ctx, NoticeMessageUpdated, c, &out); err != nil {
			return ReviewPage{}, err
		}
	}
	return page, nil
}
