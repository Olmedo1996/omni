package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
)

// RedactFunc hides sensitive data in the texts and HTML in place with rules already read, and
// returns the kinds it found (spec 0066 §4.6).
type RedactFunc func(plain []*string, html []*string) []string

// ReviewPage is one batch of the history review: the last receipt read (nil when none was
// left), how many were read and how many changed.
type ReviewPage struct {
	Last             *uuid.UUID
	Scanned, Changed int
}

// StoredReceipt is a receipt as the review reads it: its id and the event as stored.
type StoredReceipt struct {
	ID    uuid.UUID
	Event []byte
}

// ReviewReceipts hides, with redact, what the rules find in the next limit receipts after after
// (spec 0066 §4.6), in the transaction of ctx: the text, the mail subject and its HTML.
func (s *Service) ReviewReceipts(ctx context.Context, after *uuid.UUID, limit int, redact RedactFunc) (ReviewPage, error) {
	rows, err := s.d.Repo.ReviewReceipts(ctx, after, limit)
	if err != nil || len(rows) == 0 {
		return ReviewPage{}, err
	}
	last := rows[len(rows)-1].ID
	page := ReviewPage{Last: &last, Scanned: len(rows)}
	for _, r := range rows {
		var e domain.InboundEvent
		if err := json.Unmarshal(r.Event, &e); err != nil {
			// A receipt omni cannot read stays as it is; the review goes on.
			continue
		}
		plain := []*string{&e.Text}
		var html []*string
		if e.Email != nil {
			plain = append(plain, &e.Email.Subject)
			html = append(html, &e.Email.HTML)
		}
		before := []string{e.Text}
		if e.Email != nil {
			before = append(before, e.Email.Subject, e.Email.HTML)
		}
		kinds := redact(plain, html)
		after := []string{e.Text}
		if e.Email != nil {
			after = append(after, e.Email.Subject, e.Email.HTML)
		}
		if slices.Equal(before, after) {
			continue
		}
		for _, k := range kinds {
			if !slices.Contains(e.Redacted, k) {
				e.Redacted = append(e.Redacted, k)
			}
		}
		raw, err := json.Marshal(e)
		if err != nil {
			return ReviewPage{}, fmt.Errorf("channels: review receipt: %w", err)
		}
		if err := s.d.Repo.SetReviewedReceipt(ctx, r.ID, raw); err != nil {
			return ReviewPage{}, err
		}
		page.Changed++
	}
	return page, nil
}
