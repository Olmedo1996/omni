package app

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
	"github.com/Olmedo1996/omni/internal/platform/clock"
)

// The outgoing webhook events of spec 0067 §7.
const (
	WebhookOrderSent      = "order.sent"
	WebhookOrderPaid      = "order.paid"
	WebhookOrderCancelled = "order.cancelled"
	// WebhookOrderExpired is an order whose link expired unpaid (spec 0078).
	WebhookOrderExpired = "order.expired"
)

// The timeline kinds of an order, as the conversations module names them.
const (
	EventOrderSent      = "order_sent"
	EventOrderPaid      = "order_paid"
	EventOrderCancelled = "order_cancelled"
	EventOrderExpired   = "order_expired"
)

// ProblemError is an order the channel would not send, with the reason the person can fix.
type ProblemError struct{ Code string }

func (e *ProblemError) Error() string { return "catalog: order not sent: " + e.Code }

// Service runs the use cases.
type Service struct{ d Deps }

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d}
}

func (s *Service) settings(ctx context.Context) (Settings, error) {
	st, found, err := s.d.Repo.Settings(ctx)
	if err != nil {
		return Settings{}, err
	}
	if !found {
		st = Settings{Currency: domain.DefaultCurrency, LinkHours: domain.DefaultLinkHours}
	}
	if s.d.Payments != nil && s.d.Gateway != nil {
		rows, err := s.d.Payments.PaymentProviders(ctx)
		if err != nil {
			return Settings{}, err
		}
		for _, r := range rows {
			if r.Enabled {
				st.Providers = append(st.Providers, r.Provider)
			}
		}
	}
	return st, nil
}

// GetSettings returns the currency of the company.
func (s *Service) GetSettings(ctx context.Context) (Settings, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return Settings{}, err
	}
	var out Settings
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.settings(ctx)
		return err
	})
	return out, err
}

// SaveSettings stores the currency and, when given, the hours a payment link lasts (spec 0078)
// at version. Orders already built keep their currency; orders already sent keep their expiry.
func (s *Service) SaveSettings(ctx context.Context, currency string, linkHours *int, version int) (Settings, error) {
	a, err := s.d.Auth.ManageCatalog(ctx)
	if err != nil {
		return Settings{}, err
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if !domain.ValidCurrency(currency) {
		return Settings{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "currency", Code: "invalid"}}}
	}
	if linkHours != nil && !domain.ValidLinkHours(*linkHours) {
		return Settings{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "link_hours", Code: "invalid"}}}
	}
	var out Settings
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		before, err := s.settings(ctx)
		if err != nil {
			return err
		}
		if before.Version != version {
			return domain.ErrVersionConflict
		}
		hours := before.LinkHours
		if linkHours != nil {
			hours = *linkHours
		}
		st, ok, err := s.d.Repo.SaveSettings(ctx, currency, hours, version, a.UserID, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrVersionConflict
		}
		out = st
		out.Providers = before.Providers
		var changes []audit.Change
		if before.Currency != st.Currency {
			changes = append(changes, audit.Change{Field: "currency", Old: before.Currency, New: st.Currency})
		}
		if before.LinkHours != st.LinkHours {
			changes = append(changes, audit.Change{Field: "link_hours", Old: strconv.Itoa(before.LinkHours), New: strconv.Itoa(st.LinkHours)})
		}
		if len(changes) == 0 {
			return nil
		}
		return audit.Record(ctx, audit.Event{Action: "catalog.settings_changed", TargetType: audit.TargetCompany, TargetID: a.TenantID,
			Changes: changes})
	})
	return out, err
}

// Products lists a page of products.
func (s *Service) Products(ctx context.Context, f ProductFilter) ([]domain.Product, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return nil, err
	}
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	f.Q = strings.TrimSpace(f.Q)
	var out []domain.Product
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.Products(ctx, f)
		return err
	})
	return out, err
}

// CreateProduct adds a product to the catalog.
func (s *Service) CreateProduct(ctx context.Context, f domain.ProductFields) (domain.Product, error) {
	if _, err := s.d.Auth.ManageCatalog(ctx); err != nil {
		return domain.Product{}, err
	}
	f = f.Normalize()
	if err := f.Validate(); err != nil {
		return domain.Product{}, err
	}
	var out domain.Product
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		n, err := s.d.Repo.CountProducts(ctx)
		if err != nil {
			return err
		}
		if n >= domain.MaxProducts {
			return domain.ErrTooManyProducts
		}
		if out, err = s.d.Repo.InsertProduct(ctx, s.d.IDs.New(), f, s.d.Clock.Now()); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "product.created", TargetType: audit.TargetProduct, TargetID: out.ID, TargetLabel: out.Name})
	})
	return out, err
}

// UpdateProduct changes a product at version. Orders already built keep their copy.
func (s *Service) UpdateProduct(ctx context.Context, id uuid.UUID, f domain.ProductFields, version int) (domain.Product, error) {
	if _, err := s.d.Auth.ManageCatalog(ctx); err != nil {
		return domain.Product{}, err
	}
	f = f.Normalize()
	if err := f.Validate(); err != nil {
		return domain.Product{}, err
	}
	var out domain.Product
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		before, err := s.d.Repo.Product(ctx, id)
		if err != nil {
			return err
		}
		if out, err = s.d.Repo.UpdateProduct(ctx, id, f, version, s.d.Clock.Now()); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "product.updated", TargetType: audit.TargetProduct, TargetID: id, TargetLabel: out.Name,
			Changes: productChanges(before, out)})
	})
	return out, err
}

func productChanges(a, b domain.Product) []audit.Change {
	var out []audit.Change
	if a.Name != b.Name {
		out = append(out, audit.Change{Field: "name", Old: a.Name, New: b.Name})
	}
	if a.PriceMinor != b.PriceMinor {
		out = append(out, audit.Change{Field: "price_minor", Old: a.PriceMinor, New: b.PriceMinor})
	}
	if a.Active != b.Active {
		out = append(out, audit.Change{Field: "active", Old: a.Active, New: b.Active})
	}
	return out
}

// DeleteProduct removes a product; orders keep their copy of its lines.
func (s *Service) DeleteProduct(ctx context.Context, id uuid.UUID) error {
	if _, err := s.d.Auth.ManageCatalog(ctx); err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		p, err := s.d.Repo.Product(ctx, id)
		if err != nil {
			return err
		}
		ok, err := s.d.Repo.DeleteProduct(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		return audit.Record(ctx, audit.Event{Action: "product.deleted", TargetType: audit.TargetProduct, TargetID: id, TargetLabel: p.Name})
	})
}

// OrderInput is what a person sets on an order.
type OrderInput struct {
	Lines   []domain.LineInput
	Payment domain.Payment
}

func (s *Service) build(ctx context.Context, in OrderInput) ([]domain.Line, int64, domain.Payment, error) {
	p, err := domain.ValidatePayment(in.Payment)
	if err != nil {
		return nil, 0, p, err
	}
	if p.Method.Provider() {
		if err := s.providerReady(ctx, domain.Provider(p.Method)); err != nil {
			return nil, 0, p, err
		}
	}
	var ids []uuid.UUID
	for _, l := range in.Lines {
		if l.Kind == domain.LineProduct {
			ids = append(ids, l.ProductID)
		}
	}
	products, err := s.d.Repo.ProductsByID(ctx, ids)
	if err != nil {
		return nil, 0, p, err
	}
	lines, total, err := domain.BuildLines(in.Lines, products)
	return lines, total, p, err
}

// visible returns the conversation of ctx's person, or domain.ErrNotFound.
func (s *Service) visible(ctx context.Context, id uuid.UUID) (Conversation, error) {
	c, ok, err := s.d.Conversations.Visible(ctx, id)
	if err != nil {
		return Conversation{}, err
	}
	if !ok {
		return Conversation{}, domain.ErrNotFound
	}
	return c, nil
}

// CreateOrder builds a draft order in a conversation the person sees.
func (s *Service) CreateOrder(ctx context.Context, conversation uuid.UUID, in OrderInput) (domain.Order, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Order{}, err
	}
	var out domain.Order
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.visible(ctx, conversation)
		if err != nil {
			return err
		}
		lines, total, payment, err := s.build(ctx, in)
		if err != nil {
			return err
		}
		st, err := s.settings(ctx)
		if err != nil {
			return err
		}
		number, err := s.d.Repo.NextOrderNumber(ctx)
		if err != nil {
			return err
		}
		by := a.UserID
		o := domain.Order{ID: s.d.IDs.New(), ConversationID: c.ID, ContactID: c.ContactID, Number: number, Status: domain.StatusDraft,
			Currency: st.Currency, TotalMinor: total, Payment: payment, CreatedBy: &by}
		if out, err = s.d.Repo.InsertOrder(ctx, o, s.d.Clock.Now()); err != nil {
			return err
		}
		if err := s.d.Repo.ReplaceLines(ctx, out.ID, lines); err != nil {
			return err
		}
		out.Lines = lines
		return nil
	})
	return out, err
}

// order locks an order of a conversation the person sees.
func (s *Service) order(ctx context.Context, id uuid.UUID, lock bool) (domain.Order, Conversation, error) {
	o, err := s.d.Repo.Order(ctx, id, lock)
	if err != nil {
		return o, Conversation{}, err
	}
	c, err := s.visible(ctx, o.ConversationID)
	return o, c, err
}

// GetOrder returns an order of a conversation the person sees.
func (s *Service) GetOrder(ctx context.Context, id uuid.UUID) (domain.Order, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return domain.Order{}, err
	}
	var out domain.Order
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, _, err = s.order(ctx, id, false)
		return err
	})
	return out, err
}

// UpdateOrder changes the lines and the payment of an order at version. A sent order that is
// not paid goes back to draft and must be sent again.
func (s *Service) UpdateOrder(ctx context.Context, id uuid.UUID, in OrderInput, version int) (domain.Order, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Order{}, err
	}
	var (
		out domain.Order
		old domain.Order
	)
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		o, _, err := s.order(ctx, id, true)
		if err != nil {
			return err
		}
		if o.Version != version {
			return domain.ErrVersionConflict
		}
		if o.Status.Final() {
			return domain.ErrOrderClosed
		}
		old = o
		lines, total, payment, err := s.build(ctx, in)
		if err != nil {
			return err
		}
		if err := s.d.Repo.ReplaceLines(ctx, id, lines); err != nil {
			return err
		}
		if out, err = s.d.Repo.UpdateDraft(ctx, id, total, payment, s.d.Clock.Now()); err != nil {
			return err
		}
		out.Lines = lines
		return nil
	})
	if err == nil {
		s.expireOld(ctx, a.TenantID, old)
	}
	return out, err
}

// expireOld closes the provider's link an order had before a change or a cancel.
func (s *Service) expireOld(ctx context.Context, tenant uuid.UUID, old domain.Order) {
	if old.Payment.Method.Provider() && old.Payment.LinkID != nil {
		s.expire(ctx, tenant, domain.Provider(old.Payment.Method), *old.Payment.LinkID)
	}
}

// SendOrder sends the message of an order at version, as the person of ctx, and marks the
// order sent in the same transaction. A draft or an expired order can be sent; a repeat of the
// same version sends one message.
func (s *Service) SendOrder(ctx context.Context, id uuid.UUID, text string, version int) (domain.Order, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Order{}, err
	}
	if err := domain.ValidateMessage(text); err != nil {
		return domain.Order{}, err
	}
	text = strings.TrimSpace(text)
	// Through a provider, the link is made first, outside any transaction: the same version
	// asks with the same idempotency key, so two sends at once get one link.
	link, err := s.linkFor(ctx, a.TenantID, id, text, version)
	if err != nil {
		return domain.Order{}, err
	}
	var out domain.Order
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		o, c, err := s.order(ctx, id, true)
		if err != nil {
			return err
		}
		if o.Status == domain.StatusSent && o.Version == version+1 {
			out = o // the same send again: it already went
			return nil
		}
		if o.Version != version {
			return domain.ErrVersionConflict
		}
		if o.Status != domain.StatusDraft && o.Status != domain.StatusExpired {
			return domain.ErrOrderClosed
		}
		body := text
		if o.Payment.Method.Provider() {
			if link == nil {
				return domain.ErrVersionConflict // the method changed since the link was asked for
			}
			if body, err = domain.FillLink(text, link.URL); err != nil {
				return err
			}
			if err := s.d.Payments.SetPaymentLink(ctx, id, domain.Provider(o.Payment.Method), *link, domain.PaymentRef(o.ID, o.Version)); err != nil {
				return err
			}
		}
		clientID := domain.PaymentRef(o.ID, o.Version)
		msg, problem, err := s.d.Conversations.SendOrder(ctx, c.ID, body, clientID)
		if err != nil {
			return err
		}
		if problem != "" {
			return &ProblemError{Code: problem}
		}
		now := s.d.Clock.Now()
		// A provider's link expires (spec 0078); a pasted link is the company's to watch.
		var expires *time.Time
		if o.Payment.Method.Provider() {
			st, err := s.settings(ctx)
			if err != nil {
				return err
			}
			at := now.Add(time.Duration(st.LinkHours) * time.Hour)
			expires = &at
		}
		if out, err = s.d.Repo.MarkSent(ctx, id, msg, expires, now); err != nil {
			return err
		}
		out.Lines = o.Lines
		by := a.UserID
		if err := s.d.Conversations.OrderEvent(ctx, c.ID, EventOrderSent, id, o.Number, &by, now); err != nil {
			return err
		}
		return s.publish(ctx, WebhookOrderSent, c, out)
	})
	return out, err
}

// linkFor makes the provider's link of an order paid through one; nil for the other methods
// and for an order that went already.
func (s *Service) linkFor(ctx context.Context, tenant, id uuid.UUID, text string, version int) (*domain.Link, error) {
	var (
		o     domain.Order
		keys  Account
		buyer domain.Buyer
		proc  int64
		hours int
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if o, _, err = s.order(ctx, id, false); err != nil || !o.Payment.Method.Provider() || o.Version != version {
			return err
		}
		if o.Status != domain.StatusDraft && o.Status != domain.StatusExpired {
			return nil
		}
		if !strings.Contains(text, domain.LinkPlaceholder) {
			return domain.ErrNoPlaceholder
		}
		p := domain.Provider(o.Payment.Method)
		if keys, err = s.providerKeys(ctx, tenant, p); err != nil {
			return err
		}
		if !p.Charges(o.Currency) {
			return domain.ErrProviderCurrency
		}
		if p.NeedsEmail() {
			if s.d.Contacts == nil {
				return domain.ErrProviderNeedsEmail
			}
			if buyer, err = s.d.Contacts.Buyer(ctx, o.ContactID); err != nil {
				return err
			}
			if buyer.Email == "" {
				return domain.ErrProviderNeedsEmail
			}
		}
		if p == domain.ProviderBancard || p == domain.ProviderPagopar {
			if proc, err = s.d.Payments.NextProcess(ctx); err != nil {
				return err
			}
		}
		st, err := s.settings(ctx)
		hours = st.LinkHours
		return err
	})
	if err != nil || keys.Secret == "" {
		return nil, err
	}
	c := s.checkout(o, hours)
	c.Buyer, c.Process = buyer, proc
	c.NotifyURL, err = s.notifyURL(ctx, tenant, domain.Provider(o.Payment.Method))
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, gatewayTimeout)
	defer cancel()
	l, err := s.d.Gateway.CreateLink(cctx, domain.Provider(o.Payment.Method), keys, c)
	if err != nil {
		s.d.Logger.WarnContext(ctx, "catalog: could not create a payment link", "provider", string(o.Payment.Method), "error", errKind(err))
		return nil, err
	}
	return &l, nil
}

// MarkPaid marks an order paid by hand (orders.manage), with an optional note such as the
// number of a receipt. Paying a paid order again changes nothing.
func (s *Service) MarkPaid(ctx context.Context, id uuid.UUID, note *string) (domain.Order, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Order{}, err
	}
	if !a.ManagesOrders {
		return domain.Order{}, domain.ErrForbidden
	}
	note, err = domain.CleanNote(note)
	if err != nil {
		return domain.Order{}, err
	}
	var out domain.Order
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		o, c, err := s.order(ctx, id, true)
		if err != nil {
			return err
		}
		switch o.Status {
		case domain.StatusPaid:
			out = o
			return nil
		case domain.StatusCancelled:
			return domain.ErrOrderClosed
		}
		now := s.d.Clock.Now()
		by := a.UserID
		if out, err = s.d.Repo.MarkPaid(ctx, id, &by, note, now); err != nil {
			return err
		}
		out.Lines = o.Lines
		if err := s.d.Conversations.OrderEvent(ctx, c.ID, EventOrderPaid, id, o.Number, &by, now); err != nil {
			return err
		}
		// The note is not in the audit: it can hold a receipt number.
		if err := audit.Record(ctx, audit.Event{Action: "order.marked_paid", TargetType: audit.TargetOrder, TargetID: id,
			TargetLabel: "#" + strconv.FormatInt(o.Number, 10)}); err != nil {
			return err
		}
		return s.publish(ctx, WebhookOrderPaid, c, out)
	})
	return out, err
}

// CancelOrder cancels an order that is not paid: its creator may, and so may orders.manage.
func (s *Service) CancelOrder(ctx context.Context, id uuid.UUID) (domain.Order, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Order{}, err
	}
	var out, old domain.Order
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		o, c, err := s.order(ctx, id, true)
		if err != nil {
			return err
		}
		switch o.Status {
		case domain.StatusCancelled:
			out = o
			return nil
		case domain.StatusPaid:
			return domain.ErrOrderClosed
		}
		if !a.ManagesOrders && (o.CreatedBy == nil || *o.CreatedBy != a.UserID) {
			return domain.ErrForbidden
		}
		old = o
		now := s.d.Clock.Now()
		if out, err = s.d.Repo.MarkCancelled(ctx, id, now); err != nil {
			return err
		}
		out.Lines = o.Lines
		by := a.UserID
		if o.Status == domain.StatusSent || o.Status == domain.StatusExpired {
			if err := s.d.Conversations.OrderEvent(ctx, c.ID, EventOrderCancelled, id, o.Number, &by, now); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, audit.Event{Action: "order.cancelled", TargetType: audit.TargetOrder, TargetID: id,
			TargetLabel: "#" + strconv.FormatInt(o.Number, 10)}); err != nil {
			return err
		}
		return s.publish(ctx, WebhookOrderCancelled, c, out)
	})
	if err == nil {
		s.expireOld(ctx, a.TenantID, old)
	}
	return out, err
}

// ConversationOrders lists the orders of a conversation the person sees, newest first.
func (s *Service) ConversationOrders(ctx context.Context, conversation uuid.UUID) ([]domain.Order, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return nil, err
	}
	var out []domain.Order
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.visible(ctx, conversation); err != nil {
			return err
		}
		var err error
		out, err = s.d.Repo.ConversationOrders(ctx, conversation)
		return err
	})
	return out, err
}

// ContactOrders lists the orders of a contact in the conversations the person sees.
func (s *Service) ContactOrders(ctx context.Context, contact uuid.UUID) ([]domain.Order, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return nil, err
	}
	var out []domain.Order
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		all, err := s.d.Repo.ContactOrders(ctx, contact)
		if err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{}
		for _, o := range all {
			ok, known := seen[o.ConversationID]
			if !known {
				_, ok, err = s.d.Conversations.Visible(ctx, o.ConversationID)
				if err != nil {
					return err
				}
				seen[o.ConversationID] = ok
			}
			if ok {
				out = append(out, o)
			}
		}
		return nil
	})
	return out, err
}

// OrderData is the body of an order event of the outgoing webhooks.
type OrderData struct {
	ID             uuid.UUID  `json:"id"`
	Number         int64      `json:"number"`
	ConversationID uuid.UUID  `json:"conversation_id"`
	ContactID      uuid.UUID  `json:"contact_id"`
	Status         string     `json:"status"`
	Currency       string     `json:"currency"`
	TotalMinor     int64      `json:"total_minor"`
	PaymentMethod  string     `json:"payment_method"`
	PaidAt         *time.Time `json:"paid_at,omitempty"`
}

func (s *Service) publish(ctx context.Context, event string, c Conversation, o domain.Order) error {
	if s.d.Webhooks == nil {
		return nil
	}
	ok, err := s.d.Webhooks.Wants(ctx, event)
	if err != nil || !ok {
		return err
	}
	return s.d.Webhooks.Publish(ctx, event, c.InboxID, OrderData{ID: o.ID, Number: o.Number, ConversationID: o.ConversationID,
		ContactID: o.ContactID, Status: string(o.Status), Currency: o.Currency, TotalMinor: o.TotalMinor,
		PaymentMethod: string(o.Payment.Method), PaidAt: o.PaidAt})
}
