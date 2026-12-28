package domain

import (
	"errors"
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
	_, err = ValidatePayment(Payment{Method: "stripe"})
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
