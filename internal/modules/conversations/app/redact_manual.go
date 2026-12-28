package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
)

// Receipts is what hiding data by hand needs of the channels module (spec 0066 §4.5): the
// receipts it kept of a provider message take the new text, in the transaction of ctx.
type Receipts interface {
	ScrubReceipts(ctx context.Context, connection uuid.UUID, providerMessageID, text string) error
}

// UseReceipts connects the channels module, so a text hidden by hand also leaves the receipts.
func (s *Service) UseReceipts(r Receipts) { s.receipts = r }

// RedactInput is what a person hides in a message by hand: parts of its text, all of it, and
// files of it.
type RedactInput struct {
	Ranges []domain.TextRange
	All    bool
	Files  []uuid.UUID
}

// RedactMessage hides data in a stored message or note by hand (spec 0066 §4.5): the chosen
// text becomes '*', and the earlier texts, the mail HTML, the text of the channel's receipts
// and the chosen files go. It cannot be undone; what was already sent stays where it went.
// Hiding what is already hidden changes nothing.
//
// Errors: domain.ErrRedactNotAllowed, ErrNotFound, ErrForbidden, ErrInvalidRange,
// ErrFileNotInMessage.
func (s *Service) RedactMessage(ctx context.Context, conversation, message uuid.UUID, in RedactInput) (domain.Message, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	if !a.CanRedact {
		return domain.Message{}, domain.ErrRedactNotAllowed
	}
	if (len(in.Ranges) == 0 && !in.All && len(in.Files) == 0) || len(in.Files) > domain.MaxFiles {
		return domain.Message{}, domain.ErrInvalidRange
	}
	ctx = ctxTenant(ctx, a)
	var out domain.Message
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ch, _, err := s.target(ctx, a, conversation, message)
		if err != nil {
			return err
		}
		m, err := s.d.Messages.Lock(ctx, message)
		if err != nil {
			return err
		}
		body, textChanged, err := domain.RedactText(m.Body, in.Ranges, in.All)
		if err != nil {
			return err
		}
		files := slices.Compact(slices.SortedFunc(slices.Values(in.Files), func(x, y uuid.UUID) int { return compareUUID(x, y) }))
		for _, id := range files {
			if !slices.ContainsFunc(ch.m.Attachments, func(f domain.Attachment) bool { return f.ID == id }) {
				return domain.ErrFileNotInMessage
			}
		}
		if !textChanged && len(files) == 0 {
			out = ch.m
			return nil
		}
		now := s.d.Clock.Now()
		if out, err = s.d.Messages.Redact(ctx, m.ID, body, mergeKinds(m.Redactions, []string{domain.KindManual}), textChanged, now); err != nil {
			return err
		}
		if textChanged && s.receipts != nil && ch.m.ProviderMessageID != nil {
			if err := s.receipts.ScrubReceipts(ctx, ch.req.ConnectionID, *ch.m.ProviderMessageID, body); err != nil {
				return err
			}
		}
		if len(files) > 0 && s.d.Files != nil {
			if _, err := s.d.Files.RemoveFiles(ctx, a.TenantID, m.ID, files); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, audit.Event{
			Action: "messages.redacted", TargetType: audit.TargetMessage, TargetID: m.ID, TargetLabel: fmt.Sprintf("#%d", ch.c.Number),
			Changes: []audit.Change{
				{Field: "conversation_id", New: ch.c.ID.String()},
				{Field: "text", New: strconv.FormatBool(textChanged)},
				{Field: "files", New: strconv.Itoa(len(files))},
			},
		}); err != nil {
			return err
		}
		if err := s.withFile(ctx, a.TenantID, &out); err != nil {
			return err
		}
		if err := s.publishChange(ctx, WebhookMessageUpdated, ch.c, out); err != nil {
			return err
		}
		if err := s.lastMessageChanged(ctx, ch.c, out); err != nil {
			return err
		}
		return s.announce(ctx, NoticeMessageUpdated, ch.c, &out)
	})
	return out, err
}

func compareUUID(x, y uuid.UUID) int {
	for i := range x {
		if x[i] != y[i] {
			if x[i] < y[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}
