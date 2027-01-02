package domain

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestBuildLines(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	sku := "REM-1"
	products := map[uuid.UUID]Product{
		a: {ID: a, Name: "Remera", SKU: &sku, PriceMinor: 1000000, Active: true},
		b: {ID: b, Name: "Gorra", PriceMinor: 500000, Active: false},
	}
	lines, total, err := BuildLines([]LineInput{
		{Kind: LineProduct, ProductID: a, Quantity: 2},
		{Kind: LineShipping, Label: " Envío ", AmountMinor: 150000},
		{Kind: LineDiscount, Label: "Promo", AmountMinor: 200000},
	}, products)
	require.NoError(t, err)
	require.Equal(t, int64(1950000), total)
	require.Len(t, lines, 3)
	require.Equal(t, "Remera", lines[0].Name)
	require.Equal(t, int64(2000000), lines[0].AmountMinor)
	require.Equal(t, "Envío", lines[1].Name)
	require.Equal(t, int64(-200000), lines[2].AmountMinor)

	_, _, err = BuildLines(nil, products)
	require.ErrorIs(t, err, ErrEmptyOrder)
	_, _, err = BuildLines([]LineInput{{Kind: LineProduct, ProductID: b, Quantity: 1}}, products)
	require.ErrorIs(t, err, ErrProductInactive)
	_, _, err = BuildLines([]LineInput{{Kind: LineProduct, ProductID: uuid.New(), Quantity: 1}}, products)
	require.ErrorIs(t, err, ErrProductInactive)
	_, _, err = BuildLines([]LineInput{{Kind: LineProduct, ProductID: a, Quantity: 1}, {Kind: LineDiscount, Label: "Todo", AmountMinor: 1000000}}, products)
	require.ErrorIs(t, err, ErrInvalidTotal)

	_, _, err = BuildLines([]LineInput{{Kind: LineProduct, ProductID: a, Quantity: 0}, {Kind: LineShipping, AmountMinor: 1}}, products)
	var v *ValidationError
	require.True(t, errors.As(err, &v))
	require.Equal(t, []FieldError{{"lines.0.quantity", "out_of_range"}, {"lines.1.label", "required"}}, v.Fields)

	many := make([]LineInput, MaxLines+1)
	for i := range many {
		many[i] = LineInput{Kind: LineProduct, ProductID: a, Quantity: 1}
	}
	_, _, err = BuildLines(many, products)
	require.True(t, errors.As(err, &v))
}

func TestValidatePayment(t *testing.T) {
	ok := " https://pago.example.com/l/abc "
	p, err := ValidatePayment(Payment{Method: PaymentLink, URL: &ok})
	require.NoError(t, err)
	require.Equal(t, "https://pago.example.com/l/abc", *p.URL)
	p, err = ValidatePayment(Payment{})
	require.NoError(t, err)
	require.Equal(t, PaymentNone, p.Method)
	require.Nil(t, p.URL)
	for _, bad := range []string{"http://x.example.com", "javascript:alert(1)", "https://", "https://u:p@x.example.com"} {
		_, err := ValidatePayment(Payment{Method: PaymentLink, URL: &bad})
		require.Error(t, err, bad)
	}
	_, err = ValidatePayment(Payment{Method: "paypal"})
	require.Error(t, err)
}

func TestProductFields(t *testing.T) {
	empty := "  "
	f := ProductFields{Name: "  Remera ", SKU: &empty, PriceMinor: 10}.Normalize()
	require.Equal(t, "Remera", f.Name)
	require.Nil(t, f.SKU)
	require.NoError(t, f.Validate())
	require.Error(t, ProductFields{Name: "", PriceMinor: -1}.Validate())
	require.True(t, ValidCurrency("ARS"))
	require.False(t, ValidCurrency("ars"))
	require.True(t, StatusPaid.Final())
	require.False(t, StatusSent.Final())
}

func TestWebhookToken_RoundTrip(t *testing.T) {
	tenant := uuid.New()
	secret := make([]byte, 32)
	secret[0] = 9
	tok, err := NewWebhookToken(tenant, secret)
	require.NoError(t, err)
	require.Len(t, tok, 64)
	got, hash, err := ParseWebhookToken(tok)
	require.NoError(t, err)
	require.Equal(t, tenant, got)
	require.Equal(t, HashToken(tok), hash)
	for _, bad := range []string{"", tok[:63], tok + "A", strings.Repeat("!", 64), strings.Repeat("A", 64)} {
		_, _, err := ParseWebhookToken(bad)
		require.ErrorIs(t, err, ErrNotFound, bad)
	}
}

func TestFillLink(t *testing.T) {
	out, err := FillLink("Pedido #1\nPagar: {{link}}", "https://pay.example/x")
	require.NoError(t, err)
	require.Equal(t, "Pedido #1\nPagar: https://pay.example/x", out)
	_, err = FillLink("Pedido #1", "https://pay.example/x")
	require.ErrorIs(t, err, ErrNoPlaceholder)
}

func TestJudge(t *testing.T) {
	ref := "pref-1"
	order := &Order{Status: StatusSent, Currency: "ARS", TotalMinor: 1500, Payment: Payment{Method: PaymentMercadoPago, Ref: &ref}}
	paid := Notice{PaymentID: "p1", Ref: ref, Paid: true, Currency: "ars", AmountMinor: 1500}
	require.Equal(t, NoticeReason(""), Judge(paid, order))
	unpaid := paid
	unpaid.Paid = false
	require.Equal(t, ReasonNotPaid, Judge(unpaid, order))
	require.Equal(t, ReasonUnknownOrder, Judge(paid, nil))
	other := paid
	other.Ref = "pref-0"
	require.Equal(t, ReasonStaleLink, Judge(other, order))
	less := paid
	less.AmountMinor = 100
	require.Equal(t, ReasonAmountMismatch, Judge(less, order))
	closed := *order
	closed.Status = StatusPaid
	require.Equal(t, ReasonOrderClosed, Judge(paid, &closed))
	// Spec 0078: an expired order still takes a payment of its last link, not of an older one.
	expired := *order
	expired.Status = StatusExpired
	require.Equal(t, NoticeReason(""), Judge(paid, &expired))
	require.Equal(t, ReasonStaleLink, Judge(other, &expired))
	draft := *order
	draft.Status = StatusDraft
	require.Equal(t, ReasonStaleLink, Judge(paid, &draft))
}

func TestValidLinkHours(t *testing.T) {
	require.True(t, ValidLinkHours(DefaultLinkHours))
	require.True(t, ValidLinkHours(1))
	require.True(t, ValidLinkHours(720))
	require.False(t, ValidLinkHours(0))
	require.False(t, ValidLinkHours(721))
}

func TestProviderKeys_Validate(t *testing.T) {
	require.Error(t, ProviderKeys{}.Validate(true))
	require.NoError(t, ProviderKeys{}.Validate(false))
	require.Error(t, ProviderKeys{Secret: "short"}.Validate(false))
	require.Error(t, ProviderKeys{Secret: "has a space in it"}.Validate(false))
	require.NoError(t, ProviderKeys{Secret: "APP_USR-123456789", WebhookSecret: "whsec_abcdefgh"}.Validate(true))
	require.Equal(t, "…6789", Hint("APP_USR-123456789"))
}

func TestPaymentRef(t *testing.T) {
	id := uuid.New()
	ref := PaymentRef(id, 3)
	got, ok := ParsePaymentRef(ref)
	require.True(t, ok)
	require.Equal(t, id, got)
	for _, bad := range []string{"", "order-", "order-" + id.String(), "order-" + id.String() + "-x", "x-" + id.String() + "-1"} {
		_, ok := ParsePaymentRef(bad)
		require.False(t, ok, bad)
	}
}

func TestUnits(t *testing.T) {
	require.Equal(t, "1500.50", MajorUnits(150050, "ARS"))
	require.Equal(t, "0.05", MajorUnits(5, "USD"))
	require.Equal(t, "15000", MajorUnits(15000, "CLP"))
	n, ok := MinorUnits("1500.5", "ARS")
	require.True(t, ok)
	require.Equal(t, int64(150050), n)
	n, ok = MinorUnits("15000", "PYG")
	require.True(t, ok)
	require.Equal(t, int64(15000), n)
	_, ok = MinorUnits("1.234", "USD")
	require.False(t, ok)
	_, ok = MinorUnits("abc", "USD")
	require.False(t, ok)
}

// Spec 0068: which provider charges in which currency, and which have a test address.
func TestProvider_ChargesAndTestMode(t *testing.T) {
	require.True(t, ProviderBancard.Charges("pyg"))
	require.False(t, ProviderBancard.Charges("ARS"))
	require.False(t, ProviderPagopar.Charges("USD"))
	require.True(t, ProviderDlocalGo.Charges("PYG"))
	require.True(t, ProviderDlocalGo.Charges("ARS"))
	require.False(t, ProviderDlocalGo.Charges("USD"))
	require.True(t, ProviderStripe.Charges("USD"))
	require.Equal(t, "PY", DlocalCountry("PYG"))
	require.True(t, ProviderBancard.HasTestMode())
	require.True(t, ProviderDlocalGo.HasTestMode())
	require.False(t, ProviderPagopar.HasTestMode())
	require.True(t, ProviderPagopar.NeedsEmail())
	require.False(t, ProviderBancard.NeedsEmail())
	for _, p := range Providers {
		require.True(t, p.Method().Provider(), p)
	}
	require.False(t, PaymentLink.Provider())
}
