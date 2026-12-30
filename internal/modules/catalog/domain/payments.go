package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Provider is a payment service the company connects with its own account (spec 0067 §4).
type Provider string

// The providers of part 2.
const (
	ProviderMercadoPago Provider = "mercadopago"
	ProviderStripe      Provider = "stripe"
)

// Providers lists them in the order the settings show them.
var Providers = []Provider{ProviderMercadoPago, ProviderStripe}

// ValidProvider reports whether p is one of Providers.
func ValidProvider(p string) bool {
	for _, x := range Providers {
		if string(x) == p {
			return true
		}
	}
	return false
}

// Method is the payment method of an order paid through the provider.
func (p Provider) Method() PaymentMethod { return PaymentMethod(p) }

// Limits of what an admin types in.
const (
	MaxSecret   = 500
	MinSecret   = 8
	tokenSecret = 32
)

// ErrProviderNotConnected means the order is paid through a provider the company has not connected,
// or turned off.
var ErrProviderNotConnected = errors.New("catalog: payment provider not connected")

// ErrProviderRejected means the provider refused the key, or the link could not be created.
var ErrProviderRejected = errors.New("catalog: payment provider rejected the request")

// ErrProviderUnavailable means the provider did not answer.
var ErrProviderUnavailable = errors.New("catalog: payment provider unavailable")

// ProviderSettings is a connected provider as the settings show it: never its keys.
type ProviderSettings struct {
	Provider  Provider
	Enabled   bool
	Hint      string
	Version   int
	UpdatedAt time.Time
}

// ProviderKeys are what an admin pastes: the key or access token, and the secret that signs
// the notices. Empty means "keep the one saved", which only an existing provider allows.
type ProviderKeys struct {
	Secret        string
	WebhookSecret string
}

// Normalize trims both values.
func (k ProviderKeys) Normalize() ProviderKeys {
	return ProviderKeys{Secret: strings.TrimSpace(k.Secret), WebhookSecret: strings.TrimSpace(k.WebhookSecret)}
}

// Validate checks the keys; required says whether both must be present (a new provider).
func (k ProviderKeys) Validate(required bool) error {
	var v ValidationError
	check := func(field, value string) {
		switch n := utf8.RuneCountInString(value); {
		case n == 0 && required:
			v.add(field, "required")
		case n > 0 && n < MinSecret:
			v.add(field, "too_short")
		case n > MaxSecret:
			v.add(field, "too_long")
		case strings.ContainsAny(value, " \t\r\n"):
			v.add(field, "invalid")
		}
	}
	check("secret", k.Secret)
	check("webhook_secret", k.WebhookSecret)
	return v.err()
}

// Hint is what the settings show of a key: its last four characters.
func Hint(secret string) string {
	r := []rune(secret)
	if len(r) <= 8 {
		return "…"
	}
	return "…" + string(r[len(r)-4:])
}

// NewWebhookToken is the last part of the notice address: the company (16 bytes) and a
// random secret (32 bytes), base64url without padding, like the channel webhooks.
func NewWebhookToken(tenant uuid.UUID, secret []byte) (string, error) {
	if tenant == uuid.Nil || len(secret) != tokenSecret {
		return "", errors.New("catalog: bad webhook token input")
	}
	return base64.RawURLEncoding.EncodeToString(append(tenant[:], secret...)), nil
}

// ParseWebhookToken returns the company of a notice token and the hash the row keeps. A
// token that is not one of ours is ErrNotFound, without repeating it.
func ParseWebhookToken(token string) (uuid.UUID, []byte, error) {
	if len(token) != 64 {
		return uuid.Nil, nil, ErrNotFound
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 16+tokenSecret {
		return uuid.Nil, nil, ErrNotFound
	}
	tenant, err := uuid.FromBytes(raw[:16])
	if err != nil || tenant == uuid.Nil {
		return uuid.Nil, nil, ErrNotFound
	}
	return tenant, HashToken(token), nil
}

// HashToken is the SHA-256 that the row keeps of a notice token.
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// Checkout is what omni asks a provider for: one link for the whole order.
type Checkout struct {
	OrderID    uuid.UUID
	Number     int64
	Title      string
	Currency   string
	TotalMinor int64
	// NotifyURL is where the provider sends its notices; ReturnURL where the customer lands.
	NotifyURL string
	ReturnURL string
	// IdempotencyKey is the same for the same version of the order, so two tabs that send
	// it at once get one link.
	IdempotencyKey string
}

// Link is a provider's link for an order: its id at the provider and its address.
type Link struct {
	ID  string
	URL string
}

// Notice is what a verified notice of a provider says about a payment.
type Notice struct {
	// PaymentID is the provider's id of the payment, which makes a repeated notice a no-op.
	PaymentID string
	OrderID   uuid.UUID
	// Ref is omni's reference that the provider repeats (domain.PaymentRef).
	Ref      string
	Paid     bool
	Currency string
	// AmountMinor is the amount paid in minor units; -1 when omni could not read it.
	AmountMinor int64
}

// NoticeReason is why a notice did not mark its order paid.
type NoticeReason string

// The reasons a payment_events row can have.
const (
	ReasonNotPaid        NoticeReason = "not_paid"
	ReasonStaleLink      NoticeReason = "stale_link"
	ReasonAmountMismatch NoticeReason = "amount_mismatch"
	ReasonOrderClosed    NoticeReason = "order_closed"
	ReasonUnknownOrder   NoticeReason = "unknown_order"
)

// Judge decides what a verified notice does to its order: "" marks it paid.
func Judge(n Notice, o *Order) NoticeReason {
	switch {
	case !n.Paid:
		return ReasonNotPaid
	case o == nil:
		return ReasonUnknownOrder
	case o.Status == StatusPaid || o.Status == StatusCancelled:
		return ReasonOrderClosed
	case o.Payment.Ref == nil || *o.Payment.Ref != n.Ref || o.Status != StatusSent:
		return ReasonStaleLink
	case n.AmountMinor != o.TotalMinor || !strings.EqualFold(n.Currency, o.Currency):
		return ReasonAmountMismatch
	}
	return ""
}

// zeroDigits and threeDigits are the ISO 4217 currencies whose minor unit is not a cent.
var (
	zeroDigits  = map[string]bool{"BIF": true, "CLP": true, "DJF": true, "GNF": true, "ISK": true, "JPY": true, "KMF": true, "KRW": true, "PYG": true, "RWF": true, "UGX": true, "UYI": true, "VND": true, "VUV": true, "XAF": true, "XOF": true, "XPF": true}
	threeDigits = map[string]bool{"BHD": true, "IQD": true, "JOD": true, "KWD": true, "LYD": true, "OMR": true, "TND": true}
)

// CurrencyDigits is how many digits a currency has after the decimal point, as the panel
// counts them: 0 for CLP or PYG, 3 for KWD, 2 for the rest.
func CurrencyDigits(currency string) int {
	switch c := strings.ToUpper(currency); {
	case zeroDigits[c]:
		return 0
	case threeDigits[c]:
		return 3
	}
	return 2
}

// MajorUnits writes an amount in minor units as a decimal: 150050 ARS is "1500.50".
func MajorUnits(minor int64, currency string) string {
	d := CurrencyDigits(currency)
	neg := minor < 0
	if neg {
		minor = -minor
	}
	s := strconv.FormatInt(minor, 10)
	if d > 0 {
		for len(s) <= d {
			s = "0" + s
		}
		s = s[:len(s)-d] + "." + s[len(s)-d:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

// MinorUnits reads a decimal amount of a provider in minor units; false when it has more
// digits than the currency or is not a number.
func MinorUnits(major string, currency string) (int64, bool) {
	d := CurrencyDigits(currency)
	whole, frac, _ := strings.Cut(strings.TrimSpace(major), ".")
	frac = strings.TrimRight(frac, "0")
	if whole == "" || len(frac) > d {
		return 0, false
	}
	for len(frac) < d {
		frac += "0"
	}
	n, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}
