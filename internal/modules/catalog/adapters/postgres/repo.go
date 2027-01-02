// Package postgres implements the catalog persistence port with sqlc. Every method runs in the
// transaction of the context (tx.From), so row level security applies.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo is the catalog repository.
type Repo struct{}

var _ app.Repository = Repo{}

func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (T, error)) (T, error) {
	var zero T
	t, err := tx.From(ctx)
	if err != nil {
		return zero, err
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return zero, ptenancy.ErrNoTenant
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t), tenant)
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, pgx.ErrNoRows):
		return v, domain.ErrNotFound
	case errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "products_sku":
		return v, domain.ErrSKUTaken
	}
	return v, fmt.Errorf("catalog: %s: %w", what, err)
}

// Settings implements app.Repository.
func (Repo) Settings(ctx context.Context) (app.Settings, bool, error) {
	r, err := run(ctx, "get settings", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.CatalogSetting, error) {
		return q.GetCatalogSettings(ctx, tenant)
	})
	if errors.Is(err, domain.ErrNotFound) {
		return app.Settings{}, false, nil
	}
	return settingsOf(r), err == nil, err
}

func settingsOf(r sqlcgen.CatalogSetting) app.Settings {
	return app.Settings{Currency: r.Currency, LinkHours: int(r.LinkHours), Version: int(r.Version), UpdatedAt: r.UpdatedAt}
}

// SaveSettings implements app.Repository.
func (Repo) SaveSettings(ctx context.Context, currency string, linkHours, version int, by uuid.UUID, now time.Time) (app.Settings, bool, error) {
	r, err := run(ctx, "save settings", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.CatalogSetting, error) {
		return q.SaveCatalogSettings(ctx, sqlcgen.SaveCatalogSettingsParams{TenantID: tenant, Currency: currency, LinkHours: int32(linkHours), //nolint:gosec // 1 to 720
			UpdatedBy: &by, Now: now, Version: int32(version)}) //nolint:gosec // a small counter
	})
	if errors.Is(err, domain.ErrNotFound) {
		return app.Settings{}, false, nil
	}
	return settingsOf(r), err == nil, err
}

// NextOrderNumber implements app.Repository.
func (Repo) NextOrderNumber(ctx context.Context) (int64, error) {
	return run(ctx, "next order number", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.NextOrderNumber(ctx, tenant)
	})
}

func toProduct(r sqlcgen.Product) domain.Product {
	return domain.Product{ID: r.ID, Name: r.Name, SKU: r.Sku, Description: r.Description, PriceMinor: r.PriceMinor, Active: r.Active,
		Version: int(r.Version), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

// CountProducts implements app.Repository.
func (Repo) CountProducts(ctx context.Context) (int64, error) {
	return run(ctx, "count products", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.CountProducts(ctx, tenant)
	})
}

// Products implements app.Repository.
func (Repo) Products(ctx context.Context, f app.ProductFilter) ([]domain.Product, error) {
	rows, err := run(ctx, "list products", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.Product, error) {
		p := sqlcgen.ListProductsParams{TenantID: tenant, Q: f.Q, MaxRows: int32(f.Limit)} //nolint:gosec // at most 100
		if f.Active != nil {
			p.Active = pgtype.Bool{Bool: *f.Active, Valid: true}
		}
		if f.After != nil {
			p.AfterName, p.AfterID = &f.After.Name, &f.After.ID
		}
		return q.ListProducts(ctx, p)
	})
	out := make([]domain.Product, len(rows))
	for i, r := range rows {
		out[i] = toProduct(r)
	}
	return out, err
}

// Product implements app.Repository.
func (Repo) Product(ctx context.Context, id uuid.UUID) (domain.Product, error) {
	r, err := run(ctx, "get product", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Product, error) {
		return q.GetProduct(ctx, sqlcgen.GetProductParams{TenantID: tenant, ID: id})
	})
	return toProduct(r), err
}

// ProductsByID implements app.Repository.
func (Repo) ProductsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.Product, error) {
	out := map[uuid.UUID]domain.Product{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := run(ctx, "products by id", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.Product, error) {
		return q.ProductsByIDs(ctx, sqlcgen.ProductsByIDsParams{TenantID: tenant, Ids: ids})
	})
	for _, r := range rows {
		out[r.ID] = toProduct(r)
	}
	return out, err
}

// InsertProduct implements app.Repository.
func (Repo) InsertProduct(ctx context.Context, id uuid.UUID, f domain.ProductFields, now time.Time) (domain.Product, error) {
	r, err := run(ctx, "insert product", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Product, error) {
		return q.InsertProduct(ctx, sqlcgen.InsertProductParams{ID: id, TenantID: tenant, Name: f.Name, Sku: f.SKU, Description: f.Description,
			PriceMinor: f.PriceMinor, Active: f.Active, Now: now})
	})
	return toProduct(r), err
}

// UpdateProduct implements app.Repository.
func (Repo) UpdateProduct(ctx context.Context, id uuid.UUID, f domain.ProductFields, version int, now time.Time) (domain.Product, error) {
	r, err := run(ctx, "update product", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Product, error) {
		return q.UpdateProduct(ctx, sqlcgen.UpdateProductParams{Name: f.Name, Sku: f.SKU, Description: f.Description, PriceMinor: f.PriceMinor,
			Active: f.Active, Now: now, TenantID: tenant, ID: id, Version: int32(version)}) //nolint:gosec // a small counter
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Product{}, domain.ErrVersionConflict
	}
	return toProduct(r), err
}

// DeleteProduct implements app.Repository.
func (Repo) DeleteProduct(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := run(ctx, "delete product", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.DeleteProduct(ctx, sqlcgen.DeleteProductParams{TenantID: tenant, ID: id})
	})
	return n > 0, err
}

func toOrder(r sqlcgen.Order) domain.Order {
	return domain.Order{
		ID: r.ID, ConversationID: r.ConversationID, ContactID: r.ContactID, Number: r.Number, Status: domain.Status(r.Status),
		Currency: r.Currency, TotalMinor: r.TotalMinor, Payment: domain.Payment{Method: domain.PaymentMethod(r.PaymentMethod), URL: r.PaymentUrl, Ref: r.PaymentRef, LinkID: r.PaymentLinkID},
		MessageID: r.MessageID, SentAt: r.SentAt, PaidAt: r.PaidAt, PaidBy: r.PaidBy, PaidNote: r.PaidNote, CancelledAt: r.CancelledAt,
		ExpiresAt: r.ExpiresAt,
		CreatedBy: r.CreatedBy, Version: int(r.Version), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// withLines reads the lines of the orders and puts them in place.
func withLines(ctx context.Context, orders []domain.Order) ([]domain.Order, error) {
	if len(orders) == 0 {
		return orders, nil
	}
	ids := make([]uuid.UUID, len(orders))
	for i, o := range orders {
		ids[i] = o.ID
	}
	rows, err := run(ctx, "order lines", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.OrderLine, error) {
		return q.OrderLines(ctx, sqlcgen.OrderLinesParams{TenantID: tenant, OrderIds: ids})
	})
	if err != nil {
		return nil, err
	}
	by := map[uuid.UUID][]domain.Line{}
	for _, r := range rows {
		by[r.OrderID] = append(by[r.OrderID], domain.Line{Kind: domain.LineKind(r.Kind), ProductID: r.ProductID, Name: r.Name, SKU: r.Sku,
			UnitMinor: r.UnitMinor, Quantity: int(r.Quantity), AmountMinor: r.AmountMinor})
	}
	for i := range orders {
		orders[i].Lines = by[orders[i].ID]
	}
	return orders, nil
}

// InsertOrder implements app.Repository.
func (Repo) InsertOrder(ctx context.Context, o domain.Order, now time.Time) (domain.Order, error) {
	r, err := run(ctx, "insert order", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Order, error) {
		return q.InsertOrder(ctx, sqlcgen.InsertOrderParams{ID: o.ID, TenantID: tenant, ConversationID: o.ConversationID, ContactID: o.ContactID,
			Number: o.Number, Currency: o.Currency, TotalMinor: o.TotalMinor, PaymentMethod: string(o.Payment.Method), PaymentUrl: o.Payment.URL,
			CreatedBy: o.CreatedBy, Now: now})
	})
	return toOrder(r), err
}

// ReplaceLines implements app.Repository.
func (Repo) ReplaceLines(ctx context.Context, order uuid.UUID, lines []domain.Line) error {
	_, err := run(ctx, "replace order lines", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		if err := q.DeleteOrderLines(ctx, sqlcgen.DeleteOrderLinesParams{TenantID: tenant, OrderID: order}); err != nil {
			return struct{}{}, err
		}
		for i, l := range lines {
			if err := q.InsertOrderLine(ctx, sqlcgen.InsertOrderLineParams{TenantID: tenant, OrderID: order, Position: int32(i), Kind: string(l.Kind), //nolint:gosec // at most 50
				ProductID: l.ProductID, Name: l.Name, Sku: l.SKU, UnitMinor: l.UnitMinor, Quantity: int32(l.Quantity), AmountMinor: l.AmountMinor}); err != nil { //nolint:gosec // at most 9999
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

// Order implements app.Repository.
func (Repo) Order(ctx context.Context, id uuid.UUID, lock bool) (domain.Order, error) {
	r, err := run(ctx, "get order", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Order, error) {
		if lock {
			return q.LockOrder(ctx, sqlcgen.LockOrderParams{TenantID: tenant, ID: id})
		}
		return q.GetOrder(ctx, sqlcgen.GetOrderParams{TenantID: tenant, ID: id})
	})
	if err != nil {
		return domain.Order{}, err
	}
	out, err := withLines(ctx, []domain.Order{toOrder(r)})
	if err != nil {
		return domain.Order{}, err
	}
	return out[0], nil
}

func orders(ctx context.Context, rows []sqlcgen.Order, err error) ([]domain.Order, error) {
	if err != nil {
		return nil, err
	}
	out := make([]domain.Order, len(rows))
	for i, r := range rows {
		out[i] = toOrder(r)
	}
	return withLines(ctx, out)
}

// ConversationOrders implements app.Repository.
func (Repo) ConversationOrders(ctx context.Context, conversation uuid.UUID) ([]domain.Order, error) {
	rows, err := run(ctx, "conversation orders", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.Order, error) {
		return q.ConversationOrders(ctx, sqlcgen.ConversationOrdersParams{TenantID: tenant, ConversationID: conversation})
	})
	return orders(ctx, rows, err)
}

// ContactOrders implements app.Repository.
func (Repo) ContactOrders(ctx context.Context, contact uuid.UUID) ([]domain.Order, error) {
	rows, err := run(ctx, "contact orders", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.Order, error) {
		return q.ContactOrders(ctx, sqlcgen.ContactOrdersParams{TenantID: tenant, ContactID: contact})
	})
	return orders(ctx, rows, err)
}

// UpdateDraft implements app.Repository.
func (Repo) UpdateDraft(ctx context.Context, id uuid.UUID, total int64, p domain.Payment, now time.Time) (domain.Order, error) {
	r, err := run(ctx, "update order", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Order, error) {
		return q.UpdateOrderDraft(ctx, sqlcgen.UpdateOrderDraftParams{TotalMinor: total, PaymentMethod: string(p.Method), PaymentUrl: p.URL,
			Now: now, TenantID: tenant, ID: id})
	})
	return toOrder(r), err
}

// MarkSent implements app.Repository.
func (Repo) MarkSent(ctx context.Context, id, message uuid.UUID, expires *time.Time, now time.Time) (domain.Order, error) {
	r, err := run(ctx, "mark order sent", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Order, error) {
		return q.MarkOrderSent(ctx, sqlcgen.MarkOrderSentParams{MessageID: &message, ExpiresAt: expires, Now: now, TenantID: tenant, ID: id})
	})
	return toOrder(r), err
}

// MarkPaid implements app.Repository.
func (Repo) MarkPaid(ctx context.Context, id uuid.UUID, by *uuid.UUID, note *string, now time.Time) (domain.Order, error) {
	r, err := run(ctx, "mark order paid", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Order, error) {
		return q.MarkOrderPaid(ctx, sqlcgen.MarkOrderPaidParams{Now: now, PaidBy: by, PaidNote: note, TenantID: tenant, ID: id})
	})
	return toOrder(r), err
}

// MarkCancelled implements app.Repository.
func (Repo) MarkCancelled(ctx context.Context, id uuid.UUID, now time.Time) (domain.Order, error) {
	r, err := run(ctx, "cancel order", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Order, error) {
		return q.MarkOrderCancelled(ctx, sqlcgen.MarkOrderCancelledParams{Now: now, TenantID: tenant, ID: id})
	})
	return toOrder(r), err
}

// DueOrders implements app.Repository.
func (Repo) DueOrders(ctx context.Context, now time.Time, limit int) ([]domain.Order, error) {
	rows, err := run(ctx, "due orders", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.Order, error) {
		return q.DueOrders(ctx, sqlcgen.DueOrdersParams{TenantID: tenant, Now: now, MaxRows: int32(limit)}) //nolint:gosec // a small batch
	})
	out := make([]domain.Order, 0, len(rows))
	for _, r := range rows {
		out = append(out, toOrder(r))
	}
	return out, err
}

// MarkExpired implements app.Repository.
func (Repo) MarkExpired(ctx context.Context, id uuid.UUID, now time.Time) (domain.Order, error) {
	r, err := run(ctx, "expire order", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Order, error) {
		return q.MarkOrderExpired(ctx, sqlcgen.MarkOrderExpiredParams{Now: now, TenantID: tenant, ID: id})
	})
	return toOrder(r), err
}

// TenantIDs implements app.Repository: a global transaction, no company in ctx.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	return sqlcgen.New(t).CatalogTenantIDs(ctx)
}
