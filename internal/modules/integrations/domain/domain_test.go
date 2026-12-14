package domain_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

func TestToken_RoundTrip(t *testing.T) {
	tenant := uuid.New()
	secret := bytes.Repeat([]byte{7}, 32)

	token, err := domain.NewToken(tenant, secret)
	require.NoError(t, err)
	require.Len(t, token, 64, "16 bytes of company + 32 of secret, base64url without padding")
	require.NotContains(t, token, "=")

	got, hash, err := domain.ParseToken(token)
	require.NoError(t, err)
	require.Equal(t, tenant, got)
	require.Equal(t, domain.HashToken(token), hash)
	require.Len(t, hash, 32, "SHA-256")

	again, _ := domain.NewToken(tenant, bytes.Repeat([]byte{8}, 32))
	require.NotEqual(t, domain.HashToken(token), domain.HashToken(again))
}

func TestNewToken_NeedsA32ByteSecret(t *testing.T) {
	for _, n := range []int{0, 16, 31, 33} {
		_, err := domain.NewToken(uuid.New(), make([]byte, n))
		require.Error(t, err, n)
	}
	_, err := domain.NewToken(uuid.Nil, make([]byte, 32))
	require.Error(t, err, "a token for no company is a bug")
}

// A token that is not shaped like ours is rejected before any database work: ParseToken
// is what decides whether a transaction is opened at all.
func TestParseToken_RejectsWhatIsNotAToken(t *testing.T) {
	good, _ := domain.NewToken(uuid.New(), bytes.Repeat([]byte{1}, 32))
	tests := map[string]string{
		"empty":         "",
		"too short":     good[:63],
		"too long":      good + "A",
		"not base64url": strings.Repeat("!", 64),
		"standard b64":  strings.Repeat("+", 64),
		"padding":       good[:62] + "==",
		"spaces":        " " + good[1:],
		"nil company":   strings.Repeat("A", 64),
	}
	for name, in := range tests {
		t.Run(name, func(t *testing.T) {
			_, _, err := domain.ParseToken(in)
			require.ErrorIs(t, err, domain.ErrNotFound)
		})
	}
}

func TestParseToken_ErrorsNeverRepeatTheToken(t *testing.T) {
	_, _, err := domain.ParseToken("some-token-value-with-secret")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "some-token-value-with-secret")
}

func TestProviderKey(t *testing.T) {
	for _, ok := range []string{"whatsapp", "dev_fake", "a1", "telegram"} {
		require.True(t, domain.ValidProviderKey(ok), ok)
	}
	for _, bad := range []string{"", "a", "1abc", "Whats", "with space", "dash-ed", strings.Repeat("a", 33)} {
		require.False(t, domain.ValidProviderKey(bad), bad)
	}
}

var fields = []domain.Field{
	{Key: "account", Kind: domain.KindConfig, Required: true},
	{Key: "label", Kind: domain.KindConfig},
	{Key: "token", Kind: domain.KindSecret, Required: true},
}

func fieldErrs(t *testing.T, err error) []domain.FieldError {
	t.Helper()
	var ve *domain.ValidationError
	require.True(t, errors.As(err, &ve), "want a ValidationError, got %v", err)
	return ve.Fields
}

func TestValidateFields(t *testing.T) {
	ok := map[string]string{"account": "a"}
	require.NoError(t, domain.ValidateFields(fields, ok, map[string]string{"token": "t"}))
	require.NoError(t, domain.ValidateFields(fields, map[string]string{"account": "a", "label": "L"}, map[string]string{"token": "t"}))

	t.Run("missing required fields", func(t *testing.T) {
		got := fieldErrs(t, domain.ValidateFields(fields, map[string]string{}, map[string]string{}))
		require.ElementsMatch(t, []domain.FieldError{{Field: "config.account", Code: "required"}, {Field: "credentials.token", Code: "required"}}, got)
	})
	t.Run("a blank required value is missing", func(t *testing.T) {
		got := fieldErrs(t, domain.ValidateFields(fields, map[string]string{"account": "  "}, map[string]string{"token": "t"}))
		require.Equal(t, []domain.FieldError{{Field: "config.account", Code: "required"}}, got)
	})
	t.Run("a secret sent as config and the other way round", func(t *testing.T) {
		got := fieldErrs(t, domain.ValidateFields(fields, map[string]string{"account": "a", "token": "t"}, map[string]string{"token": "t", "account": "a"}))
		require.ElementsMatch(t, []domain.FieldError{{Field: "config.token", Code: "unknown_field"}, {Field: "credentials.account", Code: "unknown_field"}}, got)
	})
	t.Run("unknown fields", func(t *testing.T) {
		got := fieldErrs(t, domain.ValidateFields(fields, ok, map[string]string{"token": "t", "extra": "x"}))
		require.Equal(t, []domain.FieldError{{Field: "credentials.extra", Code: "unknown_field"}}, got)
	})
	t.Run("too long", func(t *testing.T) {
		got := fieldErrs(t, domain.ValidateFields(fields, ok, map[string]string{"token": strings.Repeat("x", domain.MaxFieldLen+1)}))
		require.Equal(t, []domain.FieldError{{Field: "credentials.token", Code: "too_long"}}, got)
	})
	t.Run("the errors never contain a value", func(t *testing.T) {
		err := domain.ValidateFields(fields, ok, map[string]string{"token": "super-secret-value", "extra": "another-secret"})
		require.Error(t, err)
		require.NotContains(t, err.Error(), "super-secret-value")
		require.NotContains(t, err.Error(), "another-secret")
	})
	t.Run("a pasted secret used as a field name is not echoed", func(t *testing.T) {
		got := fieldErrs(t, domain.ValidateFields(fields, ok, map[string]string{"token": "t", "sk_live_123456SECRET!": "x"}))
		require.Equal(t, []domain.FieldError{{Field: "credentials.(invalid)", Code: "unknown_field"}}, got)
	})
}

func TestValidateDefinition(t *testing.T) {
	require.NoError(t, domain.ValidateDefinition("dev_fake", fields))
	require.Error(t, domain.ValidateDefinition("Bad Key", fields))
	require.Error(t, domain.ValidateDefinition("p1", nil), "a provider with no fields cannot connect anything")
	require.Error(t, domain.ValidateDefinition("p1", []domain.Field{{Key: "a", Kind: domain.KindConfig}, {Key: "a", Kind: domain.KindSecret}}), "duplicated field")
	require.Error(t, domain.ValidateDefinition("p1", []domain.Field{{Key: "A b", Kind: domain.KindConfig}}), "bad field key")
	require.Error(t, domain.ValidateDefinition("p1", []domain.Field{{Key: "a", Kind: "weird"}}), "bad kind")
}

func TestStatus(t *testing.T) {
	require.True(t, domain.Connection{Status: domain.StatusActive}.Active())
	require.False(t, domain.Connection{Status: domain.StatusDisconnected}.Active())
}

func TestAccountInUse(t *testing.T) {
	other := &domain.AccountInUseError{}
	require.ErrorIs(t, other, domain.ErrAccountInUse)
	require.Equal(t, uuid.Nil, other.ConnectionID, "zero means another company's account")
	mine := &domain.AccountInUseError{ConnectionID: uuid.New()}
	var as *domain.AccountInUseError
	require.True(t, errors.As(error(mine), &as))
	require.Equal(t, mine.ConnectionID, as.ConnectionID)
}

func TestRejectedError_IsRejected(t *testing.T) {
	err := error(&domain.RejectedError{Code: "phone_not_in_business_account"})
	require.ErrorIs(t, err, domain.ErrRejected)
	require.True(t, domain.ValidRejectCode("phone_not_in_business_account"))
	require.False(t, domain.ValidRejectCode("Bad code"))
	require.False(t, domain.ValidRejectCode(strings.Repeat("a", domain.MaxRejectCode+1)))
}

func TestAccountDescribe_NeverReplacesFieldsOrTakesJunk(t *testing.T) {
	fields := []domain.Field{{Key: "account", Kind: domain.KindConfig}, {Key: "token", Kind: domain.KindSecret}}
	a := domain.Account{ExternalID: "x", Config: map[string]string{"account": "x"}, Credentials: map[string]string{"token": "t"}}
	got := a.Describe(fields, map[string]string{
		"account":      "other",
		"token":        "leak",
		"display_name": "Shop",
		"Bad Key":      "v",
		"empty":        "",
		"huge":         strings.Repeat("a", domain.MaxDescribeLen+1),
	})
	require.Equal(t, map[string]string{"account": "x", "display_name": "Shop"}, got.Config)
	require.Equal(t, map[string]string{"account": "x"}, a.Config, "the original is not changed")
	require.Equal(t, a.Credentials, got.Credentials)
}
