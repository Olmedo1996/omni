// Package domain holds the rules of the catalog and the orders (spec 0067): products in the
// company's currency, orders of a conversation with a copy of their lines, their total and the
// states an order goes through.
package domain

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of spec 0067 §5.
const (
	MaxName         = 120
	MaxSKU          = 60
	MaxDescription  = 1000
	MaxPriceMinor   = int64(1_000_000_000_000)
	MaxTotalMinor   = int64(100_000_000_000_000)
	MaxProducts     = 5000
	MaxLines        = 50
	MaxQuantity     = 9999
	MaxPaymentURL   = 2000
	MaxPaidNote     = 500
	MaxMessageRunes = 4000
	DefaultCurrency = "ARS"
)

// The failures the API tells apart.
var (
	ErrNotFound        = errors.New("catalog: not found")
	ErrVersionConflict = errors.New("catalog: version conflict")
	ErrSKUTaken        = errors.New("catalog: sku taken")
	ErrTooManyProducts = errors.New("catalog: too many products")
	// ErrEmptyOrder is an order without lines; ErrInvalidTotal one whose total is not above zero.
	ErrEmptyOrder   = errors.New("catalog: empty order")
	ErrInvalidTotal = errors.New("catalog: invalid total")
	// ErrProductInactive is a line of a product that is inactive or gone.
	ErrProductInactive = errors.New("catalog: product inactive")
	// ErrOrderClosed is a change to an order that is paid, cancelled or, for some changes, sent.
	ErrOrderClosed = errors.New("catalog: order closed")
	// ErrForbidden is a step the person may not take on this order.
	ErrForbidden = errors.New("catalog: forbidden")
)

// FieldError is a field the rules refuse, with its code.
type FieldError struct{ Field, Code string }

// ValidationError lists the fields refused.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "catalog: validation failed" }

func (e *ValidationError) add(field, code string) {
	e.Fields = append(e.Fields, FieldError{field, code})
}

func (e *ValidationError) err() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// ValidCurrency reports whether c is an ISO 4217 code shape (three capital letters).
func ValidCurrency(c string) bool { return currencyRe.MatchString(c) }

// Product is a thing the company sells, priced in the minor unit of its currency.
type Product struct {
	ID          uuid.UUID
	Name        string
	SKU         *string
	Description string
	PriceMinor  int64
	Active      bool
	Version     int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ProductFields are what a person sets on a product.
type ProductFields struct {
	Name        string
	SKU         *string
	Description string
	PriceMinor  int64
	Active      bool
}

// Normalize trims the texts and drops an empty code.
func (f ProductFields) Normalize() ProductFields {
	f.Name = strings.TrimSpace(f.Name)
	f.Description = strings.TrimSpace(f.Description)
	if f.SKU != nil {
		s := strings.TrimSpace(*f.SKU)
		if s == "" {
			f.SKU = nil
		} else {
			f.SKU = &s
		}
	}
	return f
}

// Validate checks the limits of §5.
func (f ProductFields) Validate() error {
	var v ValidationError
	switch n := utf8.RuneCountInString(f.Name); {
	case n == 0:
		v.add("name", "required")
	case n > MaxName:
		v.add("name", "too_long")
	}
	if f.SKU != nil && utf8.RuneCountInString(*f.SKU) > MaxSKU {
		v.add("sku", "too_long")
	}
	if utf8.RuneCountInString(f.Description) > MaxDescription {
		v.add("description", "too_long")
	}
	if f.PriceMinor < 0 || f.PriceMinor > MaxPriceMinor {
		v.add("price_minor", "out_of_range")
	}
	return v.err()
}

// LineKind is what a line of an order is.
type LineKind string

// The kinds of a line: a product of the catalog, the shipping cost, or a discount that subtracts.
const (
	LineProduct  LineKind = "product"
	LineShipping LineKind = "shipping"
	LineDiscount LineKind = "discount"
)

// Line is a line of an order, copied when the order is saved.
type Line struct {
	Kind        LineKind
	ProductID   *uuid.UUID
	Name        string
	SKU         *string
	UnitMinor   int64
	Quantity    int
	AmountMinor int64
}

// LineInput is a line as a person asks for it: a product and a quantity, or a shipping or
// discount line with its label and amount.
type LineInput struct {
	Kind        LineKind
	ProductID   uuid.UUID
	Quantity    int
	Label       string
	AmountMinor int64
}

// BuildLines turns the input into lines with the products' names and prices of now, and the
// total. products holds the active products of the company by id.
func BuildLines(in []LineInput, products map[uuid.UUID]Product) ([]Line, int64, error) {
	if len(in) == 0 {
		return nil, 0, ErrEmptyOrder
	}
	var v ValidationError
	if len(in) > MaxLines {
		v.add("lines", "too_many")
		return nil, 0, &v
	}
	out := make([]Line, 0, len(in))
	var total int64
	for i, l := range in {
		field := "lines." + strconv.Itoa(i)
		switch l.Kind {
		case LineProduct:
			p, ok := products[l.ProductID]
			if !ok || !p.Active {
				return nil, 0, ErrProductInactive
			}
			if l.Quantity < 1 || l.Quantity > MaxQuantity {
				v.add(field+".quantity", "out_of_range")
				continue
			}
			id := p.ID
			amount := p.PriceMinor * int64(l.Quantity)
			out = append(out, Line{Kind: LineProduct, ProductID: &id, Name: p.Name, SKU: p.SKU, UnitMinor: p.PriceMinor, Quantity: l.Quantity, AmountMinor: amount})
			total += amount
		case LineShipping, LineDiscount:
			label := strings.TrimSpace(l.Label)
			switch n := utf8.RuneCountInString(label); {
			case n == 0:
				v.add(field+".label", "required")
				continue
			case n > MaxName:
				v.add(field+".label", "too_long")
				continue
			}
			if l.AmountMinor <= 0 || l.AmountMinor > MaxPriceMinor {
				v.add(field+".amount", "out_of_range")
				continue
			}
			amount := l.AmountMinor
			if l.Kind == LineDiscount {
				amount = -amount
			}
			out = append(out, Line{Kind: l.Kind, Name: label, UnitMinor: l.AmountMinor, Quantity: 1, AmountMinor: amount})
			total += amount
		default:
			v.add(field+".kind", "invalid")
		}
		if total > MaxTotalMinor {
			v.add("lines", "total_too_large")
			return nil, 0, &v
		}
	}
	if err := v.err(); err != nil {
		return nil, 0, err
	}
	if total <= 0 {
		return nil, 0, ErrInvalidTotal
	}
	return out, total, nil
}

// Status is the state of an order.
type Status string

// The states of spec 0067 §5: draft → sent → paid; cancelled and expired besides.
const (
	StatusDraft     Status = "draft"
	StatusSent      Status = "sent"
	StatusPaid      Status = "paid"
	StatusCancelled Status = "cancelled"
	StatusExpired   Status = "expired"
)

// The hours a payment link takes payments (spec 0078): the company chooses, 72 until then.
const (
	DefaultLinkHours = 72
	MinLinkHours     = 1
	MaxLinkHours     = 720
)

// ValidLinkHours reports whether h is a number of hours a company may choose.
func ValidLinkHours(h int) bool { return h >= MinLinkHours && h <= MaxLinkHours }

// Final reports whether nothing can change the order any more.
func (s Status) Final() bool { return s == StatusPaid || s == StatusCancelled }

// PaymentMethod is how the customer pays an order.
type PaymentMethod string

// The methods: none, a link of any provider pasted by a person (part 1), or a link that omni
// creates in the company's Mercado Pago or Stripe account when it sends the order (part 2).
const (
	PaymentNone        PaymentMethod = "none"
	PaymentLink        PaymentMethod = "link"
	PaymentMercadoPago PaymentMethod = "mercadopago"
	PaymentStripe      PaymentMethod = "stripe"
	// Spec 0068: the providers of companies in Paraguay.
	PaymentBancard  PaymentMethod = "bancard"
	PaymentPagopar  PaymentMethod = "pagopar"
	PaymentDlocalGo PaymentMethod = "dlocalgo"
)

// Provider reports whether omni creates the link of the method in a provider's account.
func (m PaymentMethod) Provider() bool { return ValidProvider(string(m)) }

// LinkPlaceholder stands in the text of an order paid through a provider for the link that
// omni creates when it sends it.
const LinkPlaceholder = "{{link}}"

// ErrNoPlaceholder means the text of an order paid through a provider has no place for its link.
var ErrNoPlaceholder = errors.New("catalog: the message has no place for the payment link")

// Payment is how an order is paid. Through a provider, URL, Ref and LinkID are set when the
// order is sent: Ref is omni's reference that the provider repeats in its notices, LinkID the
// provider's id of the link (a checkout preference or session).
type Payment struct {
	Method PaymentMethod
	URL    *string
	Ref    *string
	LinkID *string
}

// PaymentRef is omni's reference of an order sent at a version: the provider repeats it in
// its notices, so a notice for a link the order no longer has is told apart.
func PaymentRef(order uuid.UUID, version int) string {
	return "order-" + order.String() + "-" + strconv.Itoa(version)
}

// ParsePaymentRef returns the order of a reference, or false.
func ParsePaymentRef(ref string) (uuid.UUID, bool) {
	rest, ok := strings.CutPrefix(ref, "order-")
	if !ok || len(rest) < 38 {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(rest[:36])
	if err != nil || rest[36] != '-' {
		return uuid.Nil, false
	}
	if _, err := strconv.Atoi(rest[37:]); err != nil {
		return uuid.Nil, false
	}
	return id, true
}

// ValidatePayment checks the method and, for a link, that it is an https address of at most
// MaxPaymentURL characters with a host.
func ValidatePayment(p Payment) (Payment, error) {
	var v ValidationError
	switch p.Method {
	case PaymentNone, "":
		return Payment{Method: PaymentNone}, nil
	case PaymentLink:
		if p.URL == nil {
			v.add("payment.url", "required")
			return p, &v
		}
		raw := strings.TrimSpace(*p.URL)
		u, err := url.Parse(raw)
		switch {
		case raw == "":
			v.add("payment.url", "required")
		case len(raw) > MaxPaymentURL:
			v.add("payment.url", "too_long")
		case err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil:
			v.add("payment.url", "invalid")
		}
		if err := v.err(); err != nil {
			return p, err
		}
		return Payment{Method: PaymentLink, URL: &raw}, nil
	case PaymentMercadoPago, PaymentStripe, PaymentBancard, PaymentPagopar, PaymentDlocalGo:
		// The link does not exist until the order is sent.
		return Payment{Method: p.Method}, nil
	}
	v.add("payment.method", "invalid")
	return p, &v
}

// Order is an order of a conversation.
type Order struct {
	ID             uuid.UUID
	ConversationID uuid.UUID
	ContactID      uuid.UUID
	Number         int64
	Status         Status
	Currency       string
	TotalMinor     int64
	Payment        Payment
	MessageID      *uuid.UUID
	SentAt         *time.Time
	PaidAt         *time.Time
	PaidBy         *uuid.UUID
	PaidNote       *string
	CancelledAt    *time.Time
	// ExpiresAt is when a sent order with a provider's link expires unpaid (spec 0078).
	ExpiresAt *time.Time
	CreatedBy *uuid.UUID
	Version   int
	CreatedAt time.Time
	UpdatedAt time.Time
	Lines     []Line
}

// CleanNote trims a note of a payment and drops an empty one.
func CleanNote(n *string) (*string, error) {
	if n == nil {
		return nil, nil
	}
	s := strings.TrimSpace(*n)
	if s == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(s) > MaxPaidNote {
		return nil, &ValidationError{Fields: []FieldError{{"note", "too_long"}}}
	}
	return &s, nil
}

// FillLink puts the provider's link in the place the person left for it in the text.
func FillLink(text, link string) (string, error) {
	if !strings.Contains(text, LinkPlaceholder) {
		return "", ErrNoPlaceholder
	}
	return strings.ReplaceAll(text, LinkPlaceholder, link), nil
}

// ValidateMessage checks the text of the message that sends an order.
func ValidateMessage(text string) error {
	switch n := utf8.RuneCountInString(strings.TrimSpace(text)); {
	case n == 0:
		return &ValidationError{Fields: []FieldError{{"text", "required"}}}
	case n > MaxMessageRunes:
		return &ValidationError{Fields: []FieldError{{"text", "too_long"}}}
	}
	return nil
}
