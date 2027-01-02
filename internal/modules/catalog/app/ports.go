// Package app holds the use cases of the catalog and the orders (spec 0067): the products and
// the currency of the company, and the orders of a conversation that are built, sent, paid and
// cancelled.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
)

// Actor is the person who asks. ManagesOrders is orders.manage.
type Actor struct {
	TenantID, UserID uuid.UUID
	ManagesOrders    bool
}

// Authorizer checks the permissions of spec 0067 §3.
type Authorizer interface {
	// Read needs conversations.read: reading the products and the orders.
	Read(ctx context.Context) (Actor, error)
	// Write needs conversations.write: building and sending orders.
	Write(ctx context.Context) (Actor, error)
	// ManageCatalog needs catalog.manage (administrators).
	ManageCatalog(ctx context.Context) (Actor, error)
}

// TxRunner opens transactions of the company of ctx.
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	// WithoutTenant runs fn in a global transaction (the sweep of spec 0078 lists the companies).
	WithoutTenant(ctx context.Context, what string, fn func(ctx context.Context) error) error
}

// IDs makes new ids.
type IDs interface{ New() uuid.UUID }

// Conversation is what the orders need of a conversation.
type Conversation struct {
	ID, ContactID, InboxID uuid.UUID
}

// Conversations is the conversations module, in the transaction of ctx.
type Conversations interface {
	// Visible returns the conversation when the person of ctx may see it.
	Visible(ctx context.Context, id uuid.UUID) (Conversation, bool, error)
	// SendOrder sends text as the person of ctx; problem is what they can fix, with nothing sent.
	SendOrder(ctx context.Context, conversation uuid.UUID, text, clientID string) (message uuid.UUID, problem string, err error)
	// Info returns a conversation whoever asks, for a provider's notice (no person).
	Info(ctx context.Context, id uuid.UUID) (Conversation, error)
	// OrderEvent records a line of the order in the conversation's history.
	OrderEvent(ctx context.Context, conversation uuid.UUID, kind string, order uuid.UUID, number int64, actor *uuid.UUID, at time.Time) error
}

// Webhooks tells the outgoing webhooks of spec 0043 about an order, in the transaction of ctx.
type Webhooks interface {
	Wants(ctx context.Context, event string) (bool, error)
	Publish(ctx context.Context, event string, inbox uuid.UUID, data any) error
}

// Settings are the catalog settings of a company. Version is 0 until they are saved once.
type Settings struct {
	Currency string
	// LinkHours is how long a provider's link takes payments before the order expires (spec 0078).
	LinkHours int
	// Providers are the payment providers connected and turned on, which orders can use.
	Providers []domain.Provider
	Version   int
	UpdatedAt time.Time
}

// ProductCursor is where a page of products continues.
type ProductCursor struct {
	Name string
	ID   uuid.UUID
}

// ProductFilter narrows the products.
type ProductFilter struct {
	Q      string
	Active *bool
	After  *ProductCursor
	Limit  int
}

// Repository stores the catalog and the orders in the transaction of ctx.
type Repository interface {
	Settings(ctx context.Context) (Settings, bool, error)
	// SaveSettings returns ok false when the version moved.
	SaveSettings(ctx context.Context, currency string, linkHours, version int, by uuid.UUID, now time.Time) (Settings, bool, error)
	NextOrderNumber(ctx context.Context) (int64, error)

	CountProducts(ctx context.Context) (int64, error)
	Products(ctx context.Context, f ProductFilter) ([]domain.Product, error)
	Product(ctx context.Context, id uuid.UUID) (domain.Product, error)
	ProductsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.Product, error)
	// InsertProduct and UpdateProduct return domain.ErrSKUTaken for a code in use.
	InsertProduct(ctx context.Context, id uuid.UUID, f domain.ProductFields, now time.Time) (domain.Product, error)
	// UpdateProduct returns domain.ErrVersionConflict when the version moved.
	UpdateProduct(ctx context.Context, id uuid.UUID, f domain.ProductFields, version int, now time.Time) (domain.Product, error)
	DeleteProduct(ctx context.Context, id uuid.UUID) (bool, error)

	InsertOrder(ctx context.Context, o domain.Order, now time.Time) (domain.Order, error)
	ReplaceLines(ctx context.Context, order uuid.UUID, lines []domain.Line) error
	Order(ctx context.Context, id uuid.UUID, lock bool) (domain.Order, error)
	ConversationOrders(ctx context.Context, conversation uuid.UUID) ([]domain.Order, error)
	ContactOrders(ctx context.Context, contact uuid.UUID) ([]domain.Order, error)
	UpdateDraft(ctx context.Context, id uuid.UUID, total int64, p domain.Payment, now time.Time) (domain.Order, error)
	// MarkSent marks the order sent; expires is when its provider's link expires, nil without one.
	MarkSent(ctx context.Context, id, message uuid.UUID, expires *time.Time, now time.Time) (domain.Order, error)
	MarkPaid(ctx context.Context, id uuid.UUID, by *uuid.UUID, note *string, now time.Time) (domain.Order, error)
	MarkCancelled(ctx context.Context, id uuid.UUID, now time.Time) (domain.Order, error)
	// DueOrders locks the sent orders whose link expired by now (spec 0078), skipping the ones
	// another sweep holds; MarkExpired returns ErrNotFound when the order is no longer sent.
	DueOrders(ctx context.Context, now time.Time, limit int) ([]domain.Order, error)
	MarkExpired(ctx context.Context, id uuid.UUID, now time.Time) (domain.Order, error)
	// TenantIDs lists every company, in a global transaction.
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
}

// Deps are the ports of the use cases.
type Deps struct {
	Auth          Authorizer
	Tx            TxRunner
	Repo          Repository
	Conversations Conversations
	Webhooks      Webhooks
	// Payments, Keyring and Gateway connect Mercado Pago and Stripe (part 2); without them
	// only the methods of part 1 work.
	Payments PaymentRepository
	Keyring  Keyring
	Gateway  Gateway
	// Contacts gives the customer's name and email to providers that ask for them (Pagopar).
	Contacts Contacts
	// PublicBaseURL is the address providers send notices to and customers come back to.
	PublicBaseURL string
	Clock         clock.Clock
	IDs           IDs
	Logger        *slog.Logger
}
