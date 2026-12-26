package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Batch sizes of the sweep.
const (
	sweepRows      = 500
	sweepDeletions = 200
)

// FetchInput is one run of the download of an incoming file.
type FetchInput struct {
	TenantID, AttachmentID, ConnectionID uuid.UUID
	Accept                               []domain.Kind
	// Last says this is the last attempt: a failure that a retry could fix becomes final.
	Last bool
}

// Fetch downloads an incoming file from its provider, checks it and stores it, outside any
// database transaction; then a short transaction marks it ready (or failed) and announces
// the message. An attachment that is gone or no longer pending is left alone, so a repeated
// job does nothing twice; the S3 key is fixed by the id, so a second upload overwrites the
// same object.
func (s *Service) Fetch(ctx context.Context, in FetchInput) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != in.TenantID {
		return domain.ErrJobTenantMismatch
	}
	var a domain.Attachment
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		a, err = s.d.Repo.Get(ctx, in.TenantID, in.AttachmentID)
		return err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if a.Status != domain.StatusPending || a.ProviderMediaRef == nil {
		return nil
	}
	start := s.d.Clock.Now()
	result, err := s.fetch(ctx, a, in)
	s.m.Fetched(ctx, result, s.d.Clock.Now().Sub(start))
	return err
}

// fetch does the work of Fetch and says how it ended, for the metrics.
func (s *Service) fetch(ctx context.Context, a domain.Attachment, in FetchInput) (string, error) {
	if s.d.Store == nil {
		return domain.ReasonUnavailable, s.fail(ctx, a, domain.ReasonUnavailable)
	}
	retry := func(err error) (string, error) {
		s.d.Logger.WarnContext(ctx, "attachment download failed", slog.String("attachment_id", a.ID.String()),
			slog.Bool("last_attempt", in.Last), slog.Any("error", err))
		if in.Last {
			return domain.ReasonUnavailable, s.fail(ctx, a, domain.ReasonUnavailable)
		}
		return "retry", err
	}
	m, err := s.d.Fetchers.Fetch(ctx, in.ConnectionID, *a.ProviderMediaRef)
	switch {
	case errors.Is(err, domain.ErrMediaGone):
		return domain.ReasonUnavailable, s.fail(ctx, a, domain.ReasonUnavailable)
	case errors.Is(err, domain.ErrTooLarge):
		return domain.ReasonTooLarge, s.fail(ctx, a, domain.ReasonTooLarge)
	case err != nil:
		return retry(err)
	}
	sp, err := spool(m.Body, s.d.TempDir, s.d.MaxBytes)
	_ = m.Body.Close()
	switch {
	case errors.Is(err, domain.ErrTooLarge):
		return domain.ReasonTooLarge, s.fail(ctx, a, domain.ReasonTooLarge)
	case errors.Is(err, domain.ErrEmpty):
		return domain.ReasonUnavailable, s.fail(ctx, a, domain.ReasonUnavailable)
	case err != nil:
		return retry(err)
	}
	defer sp.Close()
	name := a.Filename
	if name == "" {
		name = domain.SanitizeFilename(m.Filename)
	}
	ct, kind, err := Detect(sp.head, name)
	if err != nil {
		return domain.ReasonTypeNotAllowed, s.fail(ctx, a, domain.ReasonTypeNotAllowed)
	}
	if name == "" {
		name = domain.DefaultFilename(kind, ct)
	}
	if in.Accept != nil && !slices.Contains(in.Accept, kind) {
		s.m.Rejected(ctx, kind)
		return domain.ReasonKindNotAccepted, s.fail(ctx, a, domain.ReasonKindNotAccepted)
	}
	if err := s.d.Store.Put(ctx, a.Key(), sp.f, sp.size, ct); err != nil {
		return retry(err)
	}
	ready := Ready{Kind: kind, ContentType: ct, Size: sp.size, SHA256: sp.sum, Filename: name}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		changed, err := s.d.Repo.MarkReady(ctx, a.TenantID, a.ID, ready, s.d.Clock.Now())
		if err != nil || !changed {
			return err
		}
		if err := s.announce(ctx, a); err != nil {
			return err
		}
		return s.ready(ctx, a.TenantID, a.ID)
	})
	if err != nil {
		return "retry", err
	}
	s.d.Logger.InfoContext(ctx, "attachment downloaded", slog.String("attachment_id", a.ID.String()),
		slog.String("kind", string(kind)), slog.String("content_type", ct), slog.Int64("size", sp.size))
	return "ready", nil
}

// fail marks a pending attachment failed for reason and announces its message.
func (s *Service) fail(ctx context.Context, a domain.Attachment, reason string) error {
	s.d.Logger.InfoContext(ctx, "attachment failed", slog.String("attachment_id", a.ID.String()),
		slog.String("reason", reason))
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		changed, err := s.d.Repo.MarkFailed(ctx, a.TenantID, a.ID, reason, s.d.Clock.Now())
		if err != nil || !changed {
			return err
		}
		return s.announce(ctx, a)
	})
}

// ready tells the hook that a file is ready, as it is now.
func (s *Service) ready(ctx context.Context, tenant, id uuid.UUID) error {
	if s.d.Ready == nil {
		return nil
	}
	a, err := s.d.Repo.Get(ctx, tenant, id)
	if err != nil {
		return err
	}
	return s.d.Ready(ctx, a)
}

func (s *Service) announce(ctx context.Context, a domain.Attachment) error {
	if s.d.Notifier == nil {
		return nil
	}
	if a.ConversationID == nil || a.MessageID == nil {
		got, err := s.d.Repo.Get(ctx, a.TenantID, a.ID)
		if err != nil {
			return err
		}
		a = got
	}
	if a.ConversationID == nil || a.MessageID == nil {
		return nil
	}
	return s.d.Notifier.MessageUpdated(ctx, *a.ConversationID, *a.MessageID)
}

// Sweep deletes, in every company, the uploads nobody sent within domain.UnsentFor, and then
// removes from S3 the files of every deleted attachment (spec 0029 §5.10). S3 is never
// called inside a transaction: a key leaves attachment_deletions only after its file is
// gone.
func (s *Service) Sweep(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	err := s.d.Tx.WithoutTenant(ctx, "attachments sweep lists the companies", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.ListTenantIDs(ctx)
		return err
	})
	if err != nil {
		return 0, err
	}
	before := s.d.Clock.Now().Add(-domain.UnsentFor)
	var unsent int64
	for _, t := range tenants {
		for {
			var n int64
			err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
				var err error
				n, err = s.d.Repo.DeleteUnsent(ctx, t, before, sweepRows)
				return err
			})
			if err != nil {
				return unsent, err
			}
			unsent += n
			if n < sweepRows {
				break
			}
		}
	}
	files, err := s.removeFiles(ctx)
	s.m.Swept(ctx, files)
	if unsent > 0 || files > 0 {
		s.d.Logger.InfoContext(ctx, "attachments swept", slog.Int64("unsent_deleted", unsent),
			slog.Int64("files_deleted", files))
	}
	return unsent, err
}

// removeFiles deletes from S3 the files listed in attachment_deletions.
func (s *Service) removeFiles(ctx context.Context) (int64, error) {
	if s.d.Store == nil {
		return 0, nil
	}
	var done int64
	for {
		var keys []string
		err := s.d.Tx.WithoutTenant(ctx, "attachments sweep reads the files to delete", func(ctx context.Context) error {
			var err error
			keys, err = s.d.Repo.ListDeletions(ctx, sweepDeletions)
			return err
		})
		if err != nil || len(keys) == 0 {
			return done, err
		}
		for _, k := range keys {
			dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			err := s.d.Store.Delete(dctx, k)
			cancel()
			if err != nil {
				return done, err // the next sweep tries again
			}
			err = s.d.Tx.WithoutTenant(ctx, "attachments sweep forgets a deleted file", func(ctx context.Context) error {
				return s.d.Repo.DeleteDeletion(ctx, k)
			})
			if err != nil {
				return done, err
			}
			done++
		}
		if len(keys) < sweepDeletions {
			return done, nil
		}
	}
}
