package app

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Keyring seals the keys of the providers at rest (*credcrypt.Keyring).
type Keyring interface {
	Seal(plaintext, aad []byte) (blob []byte, keyID int16, err error)
	Open(blob, aad []byte, keyID int16) ([]byte, error)
}

// Keys are the opened keys of a provider. They never leave the memory of the call.
type Keys struct {
	Secret        string
	WebhookSecret string
}

// Account is a company's account at a provider: its keys and whether they are test keys.
type Account struct {
	Keys
	Test bool
}

// NoticeRequest is a notice as it reached omni.
type NoticeRequest struct {
	Header http.Header
	Query  map[string][]string
	Body   []byte
}

// ErrBadSignature is a notice that the provider did not sign with the company's secret.
var ErrBadSignature = errors.New("catalog: the payment notice is not signed by the provider")

// Gateway speaks to the providers with the company's keys.
type Gateway interface {
	// Check confirms that the keys work; domain.ErrProviderRejected when they do not.
	Check(ctx context.Context, p domain.Provider, a Account) error
	// CreateLink creates the link of an order; the same idempotency key gives the same link
	// where the provider has one.
	CreateLink(ctx context.Context, p domain.Provider, a Account, c domain.Checkout) (domain.Link, error)
	// ExpireLink closes a link so that nobody can pay it any more; nil where the provider
	// cannot.
	ExpireLink(ctx context.Context, p domain.Provider, a Account, linkID string) error
	// ReadNotice verifies a notice and says what it is about; ok false is a notice about
	// something else, which omni ignores. A notice that is not signed is ErrBadSignature.
	// ack is what the provider wants back, also for a notice omni ignores.
	ReadNotice(ctx context.Context, p domain.Provider, a Account, r NoticeRequest) (n domain.Notice, ok bool, ack domain.Ack, err error)
}

// Contacts reads what a provider asks of the customer, in the transaction of ctx.
type Contacts interface {
	Buyer(ctx context.Context, contact uuid.UUID) (domain.Buyer, error)
}

// ProviderRow is a stored provider with its sealed keys.
type ProviderRow struct {
	Provider         domain.Provider
	Enabled          bool
	TestMode         bool
	SecretEnc        []byte
	WebhookSecretEnc []byte
	TokenEnc         []byte
	TokenHash        []byte
	KeyID            int16
	Hint             string
	Version          int
	UpdatedAt        time.Time
}

// PaymentRepository stores the providers and the notices, in the transaction of ctx.
type PaymentRepository interface {
	PaymentProviders(ctx context.Context) ([]ProviderRow, error)
	// PaymentProvider and PaymentProviderByToken return domain.ErrNotFound for none.
	PaymentProvider(ctx context.Context, p domain.Provider) (ProviderRow, error)
	PaymentProviderByToken(ctx context.Context, hash []byte) (ProviderRow, error)
	// InsertPaymentProvider returns ok false when the provider is already connected;
	// UpdatePaymentProvider and DeletePaymentProvider when the version moved.
	InsertPaymentProvider(ctx context.Context, r ProviderRow, by uuid.UUID, now time.Time) (ProviderRow, bool, error)
	UpdatePaymentProvider(ctx context.Context, r ProviderRow, version int, by uuid.UUID, now time.Time) (ProviderRow, bool, error)
	DeletePaymentProvider(ctx context.Context, p domain.Provider, version int) (bool, error)
	// SetPaymentLink keeps the link a provider made for an order before it is marked sent,
	// and records it among the order's links.
	SetPaymentLink(ctx context.Context, order uuid.UUID, p domain.Provider, link domain.Link, ref string) error
	// OrderByPaymentRef locks the order that has the reference, or domain.ErrNotFound.
	OrderByPaymentRef(ctx context.Context, ref string) (domain.Order, error)
	// PaymentLink returns the order and reference of a link omni created, or domain.ErrNotFound.
	PaymentLink(ctx context.Context, p domain.Provider, linkID string) (order uuid.UUID, ref string, err error)
	// NextProcess is a new whole number for a link (Bancard, Pagopar).
	NextProcess(ctx context.Context) (int64, error)
	// InsertPaymentEvent returns false when the notice of the payment was already recorded.
	InsertPaymentEvent(ctx context.Context, e PaymentEvent) (bool, error)
}

// PaymentEvent is a notice that omni recorded.
type PaymentEvent struct {
	ID        uuid.UUID
	Provider  domain.Provider
	PaymentID string
	OrderID   *uuid.UUID
	Applied   bool
	Reason    domain.NoticeReason
	At        time.Time
}

// ProviderView is a provider as the settings show it.
type ProviderView struct {
	Provider   domain.Provider
	Connected  bool
	Settings   domain.ProviderSettings
	WebhookURL string
}

// ProviderInput is what an admin saves. Empty keys keep the saved ones.
type ProviderInput struct {
	Enabled  bool
	TestMode bool
	Keys     domain.ProviderKeys
}

// The audit action of a change to a provider; it never carries the keys.
const auditProviderChanged = "catalog.payment_provider_changed"

// ReturnPath is the page where the customer lands after paying.
const ReturnPath = "/webhooks/payments/done"

// gatewayTimeout bounds a call to a provider.
const gatewayTimeout = 10 * time.Second

var (
	meter          = otel.Meter("github.com/Olmedo1996/omni/internal/modules/catalog")
	noticeCount, _ = meter.Int64Counter("omni.catalog.payment_notices",
		metric.WithDescription("Payment notices received, by provider and outcome"))
	ordersExpired, _ = meter.Int64Counter("omni.catalog.orders_expired",
		metric.WithDescription("Sent orders whose payment link expired unpaid (spec 0078)"))
)

func countNotice(ctx context.Context, p domain.Provider, outcome string) {
	noticeCount.Add(ctx, 1, metric.WithAttributes(attribute.String("provider", string(p)), attribute.String("outcome", outcome)))
}

func aad(tenant uuid.UUID, p domain.Provider, what string) []byte {
	return credcrypt.AAD(tenant, tenant, "catalog.payment."+string(p)+"."+what)
}

func (s *Service) open(tenant uuid.UUID, r ProviderRow) (Account, error) {
	secret, err := s.d.Keyring.Open(r.SecretEnc, aad(tenant, r.Provider, "secret"), r.KeyID)
	if err != nil {
		return Account{}, errors.New("catalog: cannot open the provider key")
	}
	hook, err := s.d.Keyring.Open(r.WebhookSecretEnc, aad(tenant, r.Provider, "webhook_secret"), r.KeyID)
	if err != nil {
		return Account{}, errors.New("catalog: cannot open the provider key")
	}
	return Account{Keys: Keys{Secret: string(secret), WebhookSecret: string(hook)}, Test: r.TestMode && r.Provider.HasTestMode()}, nil
}

func (s *Service) webhookURL(tenant uuid.UUID, r ProviderRow) string {
	tok, err := s.d.Keyring.Open(r.TokenEnc, aad(tenant, r.Provider, "token"), r.KeyID)
	if err != nil || s.d.PublicBaseURL == "" {
		return ""
	}
	return strings.TrimRight(s.d.PublicBaseURL, "/") + "/webhooks/payments/" + string(r.Provider) + "/" + string(tok)
}

func toView(tenant uuid.UUID, s *Service, r ProviderRow) ProviderView {
	return ProviderView{Provider: r.Provider, Connected: true, WebhookURL: s.webhookURL(tenant, r),
		Settings: domain.ProviderSettings{Provider: r.Provider, Enabled: r.Enabled, TestMode: r.TestMode, Hint: r.Hint, Version: r.Version, UpdatedAt: r.UpdatedAt}}
}

// PaymentProviders lists every provider, connected or not (catalog.manage).
func (s *Service) PaymentProviders(ctx context.Context) ([]ProviderView, error) {
	a, err := s.d.Auth.ManageCatalog(ctx)
	if err != nil {
		return nil, err
	}
	var rows []ProviderRow
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		rows, err = s.d.Payments.PaymentProviders(ctx)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]ProviderView, 0, len(domain.Providers))
	for _, p := range domain.Providers {
		v := ProviderView{Provider: p, Settings: domain.ProviderSettings{Provider: p}}
		for _, r := range rows {
			if r.Provider == p {
				v = toView(a.TenantID, s, r)
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// SavePaymentProvider connects a provider (version 0) or changes it at version. A new key is
// tried with the provider before it is saved.
func (s *Service) SavePaymentProvider(ctx context.Context, p domain.Provider, in ProviderInput, version int) (ProviderView, error) {
	a, err := s.d.Auth.ManageCatalog(ctx)
	if err != nil {
		return ProviderView{}, err
	}
	if !domain.ValidProvider(string(p)) {
		return ProviderView{}, domain.ErrNotFound
	}
	if s.d.Gateway == nil || s.d.Keyring == nil {
		return ProviderView{}, domain.ErrProviderUnavailable
	}
	keys := in.Keys.Normalize()
	if err := keys.Validate(version == 0); err != nil {
		return ProviderView{}, err
	}
	in.TestMode = in.TestMode && p.HasTestMode()
	// The keys are tried when one changes, or when they move to the other environment.
	check, err := s.checkAccount(ctx, a.TenantID, p, keys, in.TestMode, version)
	if err != nil {
		return ProviderView{}, err
	}
	if check != nil {
		cctx, cancel := context.WithTimeout(ctx, gatewayTimeout)
		err := s.d.Gateway.Check(cctx, p, *check)
		cancel()
		if err != nil {
			return ProviderView{}, err
		}
	}
	var out ProviderRow
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		now := s.d.Clock.Now()
		var changes []audit.Change
		if version == 0 {
			r, err := s.sealNew(a.TenantID, p, keys, in.Enabled)
			if err != nil {
				return err
			}
			r.TestMode = in.TestMode
			var ok bool
			if out, ok, err = s.d.Payments.InsertPaymentProvider(ctx, r, a.UserID, now); err != nil {
				return err
			}
			if !ok {
				return domain.ErrVersionConflict
			}
			changes = []audit.Change{{Field: "connected", Old: false, New: true}}
			if in.TestMode {
				changes = append(changes, audit.Change{Field: "test_mode", Old: false, New: true})
			}
		} else {
			cur, err := s.d.Payments.PaymentProvider(ctx, p)
			if err != nil {
				return err
			}
			if cur.Version != version {
				return domain.ErrVersionConflict
			}
			r, err := s.reseal(a.TenantID, cur, keys, in.Enabled)
			if err != nil {
				return err
			}
			r.TestMode = in.TestMode
			var ok bool
			if out, ok, err = s.d.Payments.UpdatePaymentProvider(ctx, r, version, a.UserID, now); err != nil {
				return err
			}
			if !ok {
				return domain.ErrVersionConflict
			}
			if cur.Enabled != in.Enabled {
				changes = append(changes, audit.Change{Field: "enabled", Old: cur.Enabled, New: in.Enabled})
			}
			if cur.TestMode != in.TestMode {
				changes = append(changes, audit.Change{Field: "test_mode", Old: cur.TestMode, New: in.TestMode})
			}
			if keys.Secret != "" {
				changes = append(changes, audit.Change{Field: "secret", Old: cur.Hint, New: out.Hint})
			}
			if keys.WebhookSecret != "" {
				changes = append(changes, audit.Change{Field: "webhook_secret", Old: "…", New: "…"})
			}
		}
		return audit.Record(ctx, audit.Event{Action: auditProviderChanged, TargetType: audit.TargetCompany, TargetID: a.TenantID, TargetLabel: string(p), Changes: changes})
	})
	if err != nil {
		return ProviderView{}, err
	}
	return toView(a.TenantID, s, out), nil
}

// checkAccount is the account to try before saving, or nil when nothing it depends on changed.
// A new key is tried with the saved other one, so that a half change is tried too.
func (s *Service) checkAccount(ctx context.Context, tenant uuid.UUID, p domain.Provider, k domain.ProviderKeys, test bool, version int) (*Account, error) {
	if version == 0 {
		return &Account{Keys: Keys{Secret: k.Secret, WebhookSecret: k.WebhookSecret}, Test: test}, nil
	}
	var cur ProviderRow
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		cur, err = s.d.Payments.PaymentProvider(ctx, p)
		return err
	}); err != nil {
		return nil, err
	}
	if cur.Version != version {
		return nil, domain.ErrVersionConflict
	}
	// Mercado Pago and Stripe try only the key: the other value signs their notices.
	pair := p == domain.ProviderBancard || p == domain.ProviderPagopar || p == domain.ProviderDlocalGo
	if k.Secret == "" && (!pair || k.WebhookSecret == "") && cur.TestMode == test {
		return nil, nil
	}
	old, err := s.open(tenant, cur)
	if err != nil {
		return nil, err
	}
	acc := Account{Keys: old.Keys, Test: test}
	if k.Secret != "" {
		acc.Secret = k.Secret
	}
	if k.WebhookSecret != "" {
		acc.WebhookSecret = k.WebhookSecret
	}
	return &acc, nil
}

func (s *Service) sealNew(tenant uuid.UUID, p domain.Provider, k domain.ProviderKeys, enabled bool) (ProviderRow, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return ProviderRow{}, err
	}
	token, err := domain.NewWebhookToken(tenant, secret)
	if err != nil {
		return ProviderRow{}, err
	}
	r := ProviderRow{Provider: p, Enabled: enabled, Hint: domain.Hint(k.Secret), TokenHash: domain.HashToken(token)}
	return s.seal(tenant, r, k.Secret, k.WebhookSecret, token)
}

func (s *Service) reseal(tenant uuid.UUID, cur ProviderRow, k domain.ProviderKeys, enabled bool) (ProviderRow, error) {
	old, err := s.open(tenant, cur)
	if err != nil {
		return ProviderRow{}, err
	}
	tok, err := s.d.Keyring.Open(cur.TokenEnc, aad(tenant, cur.Provider, "token"), cur.KeyID)
	if err != nil {
		return ProviderRow{}, errors.New("catalog: cannot open the provider key")
	}
	secret, hook := old.Secret, old.WebhookSecret
	r := cur
	r.Enabled = enabled
	if k.Secret != "" {
		secret = k.Secret
		r.Hint = domain.Hint(k.Secret)
	}
	if k.WebhookSecret != "" {
		hook = k.WebhookSecret
	}
	return s.seal(tenant, r, secret, hook, string(tok))
}

func (s *Service) seal(tenant uuid.UUID, r ProviderRow, secret, hook, token string) (ProviderRow, error) {
	var kids [3]int16
	var err error
	if r.SecretEnc, kids[0], err = s.d.Keyring.Seal([]byte(secret), aad(tenant, r.Provider, "secret")); err != nil {
		return r, err
	}
	if r.WebhookSecretEnc, kids[1], err = s.d.Keyring.Seal([]byte(hook), aad(tenant, r.Provider, "webhook_secret")); err != nil {
		return r, err
	}
	if r.TokenEnc, kids[2], err = s.d.Keyring.Seal([]byte(token), aad(tenant, r.Provider, "token")); err != nil {
		return r, err
	}
	if kids[0] != kids[1] || kids[1] != kids[2] {
		return r, errors.New("catalog: the keyring changed while sealing")
	}
	r.KeyID = kids[0]
	return r, nil
}

// DeletePaymentProvider disconnects a provider at version. Orders sent through it keep their
// links; its notices are no longer accepted.
func (s *Service) DeletePaymentProvider(ctx context.Context, p domain.Provider, version int) error {
	a, err := s.d.Auth.ManageCatalog(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ok, err := s.d.Payments.DeletePaymentProvider(ctx, p, version)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrVersionConflict
		}
		return audit.Record(ctx, audit.Event{Action: auditProviderChanged, TargetType: audit.TargetCompany, TargetID: a.TenantID, TargetLabel: string(p),
			Changes: []audit.Change{{Field: "connected", Old: true, New: false}}})
	})
}

// providerKeys returns the opened account of an enabled provider, in the transaction of ctx.
func (s *Service) providerKeys(ctx context.Context, tenant uuid.UUID, p domain.Provider) (Account, error) {
	if s.d.Payments == nil || s.d.Keyring == nil || s.d.Gateway == nil {
		return Account{}, domain.ErrProviderNotConnected
	}
	r, err := s.d.Payments.PaymentProvider(ctx, p)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && !r.Enabled) {
		return Account{}, domain.ErrProviderNotConnected
	}
	if err != nil {
		return Account{}, err
	}
	return s.open(tenant, r)
}

// providerReady checks that the company connected and turned on a provider.
func (s *Service) providerReady(ctx context.Context, p domain.Provider) error {
	if s.d.Payments == nil || s.d.Gateway == nil || s.d.Keyring == nil {
		return domain.ErrProviderNotConnected
	}
	r, err := s.d.Payments.PaymentProvider(ctx, p)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && !r.Enabled) {
		return domain.ErrProviderNotConnected
	}
	return err
}

// notifyURL is the address of the company's notices of a provider.
func (s *Service) notifyURL(ctx context.Context, tenant uuid.UUID, p domain.Provider) (string, error) {
	var u string
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		r, err := s.d.Payments.PaymentProvider(ctx, p)
		if err != nil {
			return err
		}
		u = s.webhookURL(tenant, r)
		return nil
	})
	return u, err
}

// checkout is what omni asks the provider for an order sent at its current version.
func (s *Service) checkout(o domain.Order, hours int) domain.Checkout {
	base := strings.TrimRight(s.d.PublicBaseURL, "/")
	ref := domain.PaymentRef(o.ID, o.Version)
	c := domain.Checkout{OrderID: o.ID, Number: o.Number, Title: "Pedido #" + strconv.FormatInt(o.Number, 10),
		Currency: o.Currency, TotalMinor: o.TotalMinor, ReturnURL: base + ReturnPath, IdempotencyKey: ref,
		PayBy: s.d.Clock.Now().Add(time.Duration(hours) * time.Hour)}
	c.Lines = checkoutLines(o, c.Title)
	return c
}

// checkoutLines lists the products and the shipping; with a discount, one line with the
// total, so that the lines add up to what the customer pays.
func checkoutLines(o domain.Order, title string) []domain.CheckoutLine {
	var out []domain.CheckoutLine
	for _, l := range o.Lines {
		switch l.Kind {
		case domain.LineDiscount:
			return []domain.CheckoutLine{{Name: title, Quantity: 1, AmountMinor: o.TotalMinor}}
		case domain.LineShipping:
			out = append(out, domain.CheckoutLine{Name: l.Name, Quantity: 1, AmountMinor: l.AmountMinor})
		default:
			out = append(out, domain.CheckoutLine{Name: l.Name, Quantity: l.Quantity, AmountMinor: l.AmountMinor})
		}
	}
	if len(out) == 0 {
		out = []domain.CheckoutLine{{Name: title, Quantity: 1, AmountMinor: o.TotalMinor}}
	}
	return out
}

// expire closes an old link of an order after its transaction, best effort: a notice for it
// no longer matches the order anyway.
func (s *Service) expire(ctx context.Context, tenant uuid.UUID, p domain.Provider, linkID string) {
	var k Account
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		k, err = s.providerKeys(ctx, tenant, p)
		return err
	})
	if err == nil {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), gatewayTimeout)
		err = s.d.Gateway.ExpireLink(cctx, p, k, linkID)
		cancel()
	}
	if err != nil {
		s.d.Logger.WarnContext(ctx, "catalog: could not expire a payment link", "provider", string(p), "error", errKind(err))
	}
}

// errKind names an error without its text, which can carry what a provider answered.
func errKind(err error) string {
	switch {
	case errors.Is(err, domain.ErrProviderNotConnected):
		return "not_connected"
	case errors.Is(err, domain.ErrProviderRejected):
		return "rejected"
	case errors.Is(err, domain.ErrProviderUnavailable), errors.Is(err, context.DeadlineExceeded):
		return "unavailable"
	}
	return "error"
}

// HandleNotice receives a notice of a provider at the address of a company. A notice that is
// not signed, or that is about something else, changes nothing; a repeated notice either. A
// notice of a paid link that the order still has, for its amount, marks the order paid.
// ctx has no company: the token carries it.
// The answer is what the provider wants back with status 200, also for a notice that changed
// nothing.
func (s *Service) HandleNotice(ctx context.Context, provider, token string, req NoticeRequest) (domain.Ack, error) {
	p := domain.Provider(provider)
	if !domain.ValidProvider(provider) || s.d.Payments == nil || s.d.Gateway == nil || s.d.Keyring == nil {
		return nil, domain.ErrNotFound
	}
	tenant, hash, err := domain.ParseWebhookToken(token)
	if err != nil {
		return nil, err
	}
	ctx = ptenancy.WithTenantID(ctx, tenant)
	var keys Account
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		r, err := s.d.Payments.PaymentProviderByToken(ctx, hash)
		if err != nil {
			return err
		}
		if r.Provider != p {
			return domain.ErrNotFound
		}
		keys, err = s.open(tenant, r)
		return err
	}); err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, gatewayTimeout)
	n, ok, ack, err := s.d.Gateway.ReadNotice(cctx, p, keys, req)
	cancel()
	switch {
	case errors.Is(err, ErrBadSignature):
		countNotice(ctx, p, "bad_signature")
		return nil, err
	case err != nil:
		countNotice(ctx, p, "error")
		return nil, err
	case !ok:
		countNotice(ctx, p, "other")
		return ack, nil
	case !n.Paid:
		// Not recorded: the same payment can be paid later, and its notice then counts.
		countNotice(ctx, p, string(domain.ReasonNotPaid))
		return ack, nil
	}
	outcome := "applied"
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if n.Ref == "" && n.LinkID != "" {
			// The provider repeats only its id of the link: omni's record of it says which
			// order and version it was made for.
			id, ref, err := s.d.Payments.PaymentLink(ctx, p, n.LinkID)
			switch {
			case err == nil:
				n.OrderID, n.Ref = id, ref
			case !errors.Is(err, domain.ErrNotFound):
				return err
			}
		}
		var order *domain.Order
		o, err := s.d.Payments.OrderByPaymentRef(ctx, n.Ref)
		if errors.Is(err, domain.ErrNotFound) && n.OrderID != uuid.Nil {
			// A link the order no longer has: its order tells a stale link from a stranger.
			o, err = s.d.Repo.Order(ctx, n.OrderID, true)
		}
		switch {
		case err == nil && (n.OrderID == uuid.Nil || n.OrderID == o.ID) && o.Payment.Method == p.Method():
			order = &o
		case err != nil && !errors.Is(err, domain.ErrNotFound):
			return err
		}
		reason := domain.Judge(n, order)
		if order == nil && reason == "" {
			reason = domain.ReasonUnknownOrder
		}
		now := s.d.Clock.Now()
		e := PaymentEvent{ID: s.d.IDs.New(), Provider: p, PaymentID: n.PaymentID, Applied: reason == "", Reason: reason, At: now}
		if order != nil {
			e.OrderID = &order.ID
		}
		fresh, err := s.d.Payments.InsertPaymentEvent(ctx, e)
		if err != nil {
			return err
		}
		if !fresh {
			outcome = "repeated"
			return nil
		}
		if reason != "" {
			outcome = string(reason)
			return nil
		}
		return s.paidBySystem(ctx, *order, now)
	})
	if err != nil {
		return nil, err
	}
	countNotice(ctx, p, outcome)
	return ack, nil
}

// paidBySystem marks an order paid by its provider's notice, in the transaction of ctx.
func (s *Service) paidBySystem(ctx context.Context, o domain.Order, now time.Time) error {
	out, err := s.d.Repo.MarkPaid(ctx, o.ID, nil, nil, now)
	if err != nil {
		return err
	}
	if err := s.d.Conversations.OrderEvent(ctx, o.ConversationID, EventOrderPaid, o.ID, o.Number, nil, now); err != nil {
		return err
	}
	c, err := s.d.Conversations.Info(ctx, o.ConversationID)
	if err != nil {
		return err
	}
	return s.publish(ctx, WebhookOrderPaid, c, out)
}
