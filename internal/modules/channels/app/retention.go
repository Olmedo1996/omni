package app

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Retention of finished receipts (spec 0010, hardening): the normalised event holds the contact's
// text, so it is kept only as long as a provider could still replay it.
const (
	ReceiptRetention = 30 * 24 * time.Hour
	purgeBatch       = 1000
)

// PurgeReceipts deletes the finished receipts older than ReceiptRetention of every
// company, in batches (one short transaction each). Pending receipts are never touched.
// It is idempotent and returns how many it deleted.
func (s *Service) PurgeReceipts(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "channels.purge_receipts.tenants", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, fmt.Errorf("channels: list companies: %w", err)
	}
	before := s.d.Clock.Now().Add(-ReceiptRetention)
	var total int64
	for _, t := range tenants {
		for {
			var n int64
			err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
				var err error
				n, err = s.d.Repo.PurgeReceipts(ctx, before, purgeBatch)
				return err
			})
			if err != nil {
				return total, fmt.Errorf("channels: purge receipts: %w", err)
			}
			total += n
			if n < purgeBatch {
				break
			}
		}
	}
	return total, nil
}
