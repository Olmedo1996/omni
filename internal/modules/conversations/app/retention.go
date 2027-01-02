package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Spec 0085: the company's retention. These run as the system in the company of ctx and check
// no permission: the privacy module calls them from its daily job and its settings page.

// RetentionRepository reads and deletes what the retention takes, in the transaction of ctx.
// keepTag "" keeps nothing apart.
type RetentionRepository interface {
	CountConversations(ctx context.Context, before time.Time, keepTag string) (int64, error)
	DeleteConversations(ctx context.Context, before time.Time, keepTag string, limit int) ([]uuid.UUID, error)
	CountFiles(ctx context.Context, before time.Time, keepTag string) (int64, error)
	ExpiredFileMessages(ctx context.Context, before time.Time, keepTag string, limit int) ([]uuid.UUID, error)
	MarkFilesExpired(ctx context.Context, message uuid.UUID) error
}

var errNoTenant = errors.New("conversations: retention needs a company")

func (s *Service) retentionCtx(ctx context.Context) (context.Context, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok || s.d.Retention == nil {
		return ctx, errNoTenant
	}
	return ctxTenant(ctx, Actor{TenantID: t}), nil
}

// RetentionCounts says how many resolved conversations before convBefore, and how many files
// of messages before filesBefore, the retention would delete now; a nil time counts nothing.
func (s *Service) RetentionCounts(ctx context.Context, convBefore, filesBefore *time.Time, keepTag string) (conversations, files int64, err error) {
	ctx, err = s.retentionCtx(ctx)
	if err != nil {
		return 0, 0, err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if convBefore != nil {
			if conversations, err = s.d.Retention.CountConversations(ctx, *convBefore, keepTag); err != nil {
				return err
			}
		}
		if filesBefore != nil {
			files, err = s.d.Retention.CountFiles(ctx, *filesBefore, keepTag)
		}
		return err
	})
	return conversations, files, err
}

// PurgeResolved deletes up to limit conversations resolved before before, the oldest first,
// with their messages, notes, files and history. It cannot be undone.
func (s *Service) PurgeResolved(ctx context.Context, before time.Time, keepTag string, limit int) (int, error) {
	ctx, err := s.retentionCtx(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ids, err := s.d.Retention.DeleteConversations(ctx, before, keepTag, limit)
		n = len(ids)
		return err
	})
	return n, err
}

// ExpireFiles deletes the files of up to limit messages with files older than before, and
// marks each message so the thread says where they went. It returns how many messages lost
// their files.
func (s *Service) ExpireFiles(ctx context.Context, before time.Time, keepTag string, limit int) (int, error) {
	ctx, err := s.retentionCtx(ctx)
	if err != nil {
		return 0, err
	}
	if s.d.Files == nil {
		return 0, nil
	}
	tenant, _ := ptenancy.TenantID(ctx)
	n := 0
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ids, err := s.d.Retention.ExpiredFileMessages(ctx, before, keepTag, limit)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := s.d.Files.RemoveForMessage(ctx, tenant, id); err != nil {
				return err
			}
			if err := s.d.Retention.MarkFilesExpired(ctx, id); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}
