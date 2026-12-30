package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
)

var _ app.PaymentRepository = Repo{}

func toProvider(r sqlcgen.PaymentProvider) app.ProviderRow {
	return app.ProviderRow{Provider: domain.Provider(r.Provider), Enabled: r.Enabled, TestMode: r.TestMode, SecretEnc: r.SecretEnc,
		WebhookSecretEnc: r.WebhookSecretEnc, TokenEnc: r.WebhookTokenEnc, TokenHash: r.WebhookTokenHash, KeyID: r.KeyID,
		Hint: r.SecretHint, Version: int(r.Version), UpdatedAt: r.UpdatedAt}
}

// PaymentProviders implements app.PaymentRepository.
func (Repo) PaymentProviders(ctx context.Context) ([]app.ProviderRow, error) {
	rows, err := run(ctx, "list payment providers", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.PaymentProvider, error) {
		return q.PaymentProviders(ctx, tenant)
	})
	if err != nil {
		return nil, err
	}
	out := make([]app.ProviderRow, len(rows))
	for i, r := range rows {
		out[i] = toProvider(r)
	}
	return out, nil
}

// PaymentProvider implements app.PaymentRepository.
func (Repo) PaymentProvider(ctx context.Context, p domain.Provider) (app.ProviderRow, error) {
	r, err := run(ctx, "get payment provider", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.PaymentProvider, error) {
		return q.GetPaymentProvider(ctx, sqlcgen.GetPaymentProviderParams{TenantID: tenant, Provider: string(p)})
	})
	return toProvider(r), err
}

// PaymentProviderByToken implements app.PaymentRepository.
func (Repo) PaymentProviderByToken(ctx context.Context, hash []byte) (app.ProviderRow, error) {
	r, err := run(ctx, "payment provider by token", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.PaymentProvider, error) {
		return q.PaymentProviderByToken(ctx, sqlcgen.PaymentProviderByTokenParams{TenantID: tenant, WebhookTokenHash: hash})
	})
	return toProvider(r), err
}

// InsertPaymentProvider implements app.PaymentRepository.
func (Repo) InsertPaymentProvider(ctx context.Context, p app.ProviderRow, by uuid.UUID, now time.Time) (app.ProviderRow, bool, error) {
	r, err := run(ctx, "insert payment provider", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.PaymentProvider, error) {
		return q.InsertPaymentProvider(ctx, sqlcgen.InsertPaymentProviderParams{TenantID: tenant, Provider: string(p.Provider),
			Enabled: p.Enabled, TestMode: p.TestMode, SecretEnc: p.SecretEnc, WebhookSecretEnc: p.WebhookSecretEnc, KeyID: p.KeyID, SecretHint: p.Hint,
			WebhookTokenEnc: p.TokenEnc, WebhookTokenHash: p.TokenHash, UpdatedBy: &by, Now: now})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return app.ProviderRow{}, false, nil
	}
	return toProvider(r), err == nil, err
}

// UpdatePaymentProvider implements app.PaymentRepository.
func (Repo) UpdatePaymentProvider(ctx context.Context, p app.ProviderRow, version int, by uuid.UUID, now time.Time) (app.ProviderRow, bool, error) {
	r, err := run(ctx, "update payment provider", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.PaymentProvider, error) {
		return q.UpdatePaymentProvider(ctx, sqlcgen.UpdatePaymentProviderParams{TenantID: tenant, Provider: string(p.Provider),
			Enabled: p.Enabled, TestMode: p.TestMode, SecretEnc: p.SecretEnc, WebhookSecretEnc: p.WebhookSecretEnc, KeyID: p.KeyID, SecretHint: p.Hint,
			UpdatedBy: &by, Now: now, Version: int32(version)}) //nolint:gosec // a version is small
	})
	if errors.Is(err, domain.ErrNotFound) {
		return app.ProviderRow{}, false, nil
	}
	return toProvider(r), err == nil, err
}

// DeletePaymentProvider implements app.PaymentRepository.
func (Repo) DeletePaymentProvider(ctx context.Context, p domain.Provider, version int) (bool, error) {
	n, err := run(ctx, "delete payment provider", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.DeletePaymentProvider(ctx, sqlcgen.DeletePaymentProviderParams{TenantID: tenant, Provider: string(p),
			Version: int32(version)}) //nolint:gosec // a version is small
	})
	return n == 1, err
}

// SetPaymentLink implements app.PaymentRepository.
func (Repo) SetPaymentLink(ctx context.Context, order uuid.UUID, p domain.Provider, link domain.Link, ref string) error {
	_, err := run(ctx, "set payment link", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		if err := q.SetOrderPaymentLink(ctx, sqlcgen.SetOrderPaymentLinkParams{TenantID: tenant, ID: order,
			PaymentUrl: &link.URL, PaymentRef: &ref, PaymentLinkID: &link.ID}); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, q.InsertPaymentLink(ctx, sqlcgen.InsertPaymentLinkParams{TenantID: tenant, Provider: string(p),
			LinkID: link.ID, OrderID: order, Ref: ref})
	})
	return err
}

// PaymentLink implements app.PaymentRepository.
func (Repo) PaymentLink(ctx context.Context, p domain.Provider, linkID string) (uuid.UUID, string, error) {
	r, err := run(ctx, "get payment link", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.GetPaymentLinkRow, error) {
		return q.GetPaymentLink(ctx, sqlcgen.GetPaymentLinkParams{TenantID: tenant, Provider: string(p), LinkID: linkID})
	})
	return r.OrderID, r.Ref, err
}

// NextProcess implements app.PaymentRepository.
func (Repo) NextProcess(ctx context.Context) (int64, error) {
	return run(ctx, "next payment process", func(ctx context.Context, q *sqlcgen.Queries, _ uuid.UUID) (int64, error) {
		return q.NextPaymentProcess(ctx)
	})
}

// OrderByPaymentRef implements app.PaymentRepository.
func (Repo) OrderByPaymentRef(ctx context.Context, ref string) (domain.Order, error) {
	r, err := run(ctx, "order by payment ref", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Order, error) {
		return q.OrderByPaymentRef(ctx, sqlcgen.OrderByPaymentRefParams{TenantID: tenant, PaymentRef: &ref})
	})
	return toOrder(r), err
}

// InsertPaymentEvent implements app.PaymentRepository.
func (Repo) InsertPaymentEvent(ctx context.Context, e app.PaymentEvent) (bool, error) {
	outcome := "ignored"
	if e.Applied {
		outcome = "applied"
	}
	var reason *string
	if e.Reason != "" {
		r := string(e.Reason)
		reason = &r
	}
	_, err := run(ctx, "insert payment event", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (uuid.UUID, error) {
		return q.InsertPaymentEvent(ctx, sqlcgen.InsertPaymentEventParams{ID: e.ID, TenantID: tenant, Provider: string(e.Provider),
			PaymentID: e.PaymentID, OrderID: e.OrderID, Outcome: outcome, Reason: reason, Now: e.At})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}
