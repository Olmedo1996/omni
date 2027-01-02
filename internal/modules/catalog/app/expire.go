package app

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// expireBatch bounds the orders one sweep of a company expires.
const expireBatch = 100

// ExpireDue expires the sent orders whose provider's link is past its time (spec 0078), company
// by company: each becomes expired with a line in its conversation and a webhook, and its link
// is closed at the provider after the transaction, where the provider allows it. A failing
// company does not stop the others.
func (s *Service) ExpireDue(ctx context.Context) error {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "catalog: list companies to expire orders", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return err
	}
	for _, t := range tenants {
		n, err := s.expireDue(ptenancy.WithTenantID(ctx, t), t)
		if err != nil {
			s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "catalog: expiring the orders of a company failed",
				slog.String("tenant_id", t.String()), slog.String("error", err.Error()))
			continue
		}
		if n > 0 {
			ordersExpired.Add(ctx, int64(n))
		}
	}
	return nil
}

func (s *Service) expireDue(ctx context.Context, tenant uuid.UUID) (int, error) {
	var gone []domain.Order
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		now := s.d.Clock.Now()
		due, err := s.d.Repo.DueOrders(ctx, now, expireBatch)
		if err != nil || len(due) == 0 {
			return err
		}
		for _, o := range due {
			out, err := s.d.Repo.MarkExpired(ctx, o.ID, now)
			if err != nil {
				return err
			}
			if err := s.d.Conversations.OrderEvent(ctx, o.ConversationID, EventOrderExpired, o.ID, o.Number, nil, now); err != nil {
				return err
			}
			c, err := s.d.Conversations.Info(ctx, o.ConversationID)
			if err != nil {
				return err
			}
			out.Lines = o.Lines
			if err := s.publish(ctx, WebhookOrderExpired, c, out); err != nil {
				return err
			}
			gone = append(gone, o)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, o := range gone {
		s.expireOld(ctx, tenant, o)
	}
	return len(gone), nil
}
