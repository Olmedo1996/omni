package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
)

func ptr[T any](v T) *T { return &v }

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	ve, ok := err.(*domain.ValidationError)
	require.True(t, ok, "want *ValidationError, got %v", err)
	out := map[string]string{}
	for _, f := range ve.Fields {
		out[f.Field] = f.Code
	}
	return out
}

func TestNewSettings_Defaults(t *testing.T) {
	s, err := domain.NewSettings("  Ventas  ", nil, nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, "Ventas", s.Name, "trimmed")
	require.Equal(t, domain.ReplyOpen, s.ReplyPolicy)
	require.Equal(t, 7, s.ReopenWindowDays)
	require.Equal(t, domain.StyleFriendly, s.SenderNameStyle)
	require.Nil(t, s.BusinessName)
}

func TestNewSettings_Valid(t *testing.T) {
	s, err := domain.NewSettings("Soporte", ptr(domain.ReplyAssigneeOnly), ptr(0), ptr(domain.StyleProfessional), ptr(" ACME SL "))
	require.NoError(t, err)
	require.Equal(t, domain.ReplyAssigneeOnly, s.ReplyPolicy)
	require.Zero(t, s.ReopenWindowDays, "0 means never reopen")
	require.Equal(t, "ACME SL", *s.BusinessName)

	s, err = domain.NewSettings("x", nil, ptr(365), nil, ptr("   "))
	require.NoError(t, err)
	require.Equal(t, 365, s.ReopenWindowDays)
	require.Nil(t, s.BusinessName, "a blank business name is none")
}

func TestNewSettings_Invalid(t *testing.T) {
	long := strings.Repeat("ñ", 101) // 101 characters, 202 bytes: the limit counts characters
	tests := map[string]struct {
		name   string
		policy *domain.ReplyPolicy
		days   *int
		style  *domain.SenderNameStyle
		biz    *string
		want   map[string]string
	}{
		"empty name":   {name: "   ", want: map[string]string{"name": "required"}},
		"long name":    {name: long, want: map[string]string{"name": "too_long"}},
		"control char": {name: "a\nb", want: map[string]string{"name": "invalid"}},
		"tab":          {name: "a\tb", want: map[string]string{"name": "invalid"}},
		"policy":       {name: "x", policy: ptr(domain.ReplyPolicy("nobody")), want: map[string]string{"reply_policy": "invalid"}},
		"days high":    {name: "x", days: ptr(366), want: map[string]string{"reopen_window_days": "out_of_range"}},
		"days low":     {name: "x", days: ptr(-1), want: map[string]string{"reopen_window_days": "out_of_range"}},
		"style":        {name: "x", style: ptr(domain.SenderNameStyle("loud")), want: map[string]string{"sender_name_style": "invalid"}},
		"long biz":     {name: "x", biz: ptr(strings.Repeat("b", 101)), want: map[string]string{"business_name": "too_long"}},
		"several":      {name: "", days: ptr(999), want: map[string]string{"name": "required", "reopen_window_days": "out_of_range"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := domain.NewSettings(tt.name, tt.policy, tt.days, tt.style, tt.biz)
			require.Equal(t, tt.want, fieldsOf(t, err))
		})
	}
	// The hundredth character is fine.
	_, err := domain.NewSettings(strings.Repeat("ñ", 100), nil, nil, nil, nil)
	require.NoError(t, err)
}

func TestPatch_AppliesOnlyWhatIsGiven(t *testing.T) {
	cur := domain.Settings{Name: "Ventas", ReplyPolicy: domain.ReplyOpen, ReopenWindowDays: 7, SenderNameStyle: domain.StyleFriendly, BusinessName: ptr("Acme")}

	got, changed, err := cur.Apply(domain.Patch{})
	require.NoError(t, err)
	require.Equal(t, cur, got)
	require.Empty(t, changed)

	got, changed, err = cur.Apply(domain.Patch{Name: ptr("Soporte"), ReopenWindowDays: ptr(30), BusinessName: ptr("")})
	require.NoError(t, err)
	require.Equal(t, "Soporte", got.Name)
	require.Equal(t, 30, got.ReopenWindowDays)
	require.Nil(t, got.BusinessName, `"" clears the business name`)
	require.Equal(t, domain.ReplyOpen, got.ReplyPolicy, "untouched")
	require.Equal(t, []string{"name", "reopen_window_days", "business_name"}, changed, "only the names of the fields, for the log")

	_, _, err = cur.Apply(domain.Patch{ReopenWindowDays: ptr(1000)})
	require.Equal(t, map[string]string{"reopen_window_days": "out_of_range"}, fieldsOf(t, err))

	// A value equal to the current one is not a change.
	_, changed, _ = cur.Apply(domain.Patch{Name: ptr("Ventas")})
	require.Empty(t, changed)
}

func TestMemberLimit(t *testing.T) {
	require.NoError(t, domain.CheckMemberCount(0))
	require.NoError(t, domain.CheckMemberCount(domain.MaxMembersPerRequest))
	require.Error(t, domain.CheckMemberCount(domain.MaxMembersPerRequest+1))
}
