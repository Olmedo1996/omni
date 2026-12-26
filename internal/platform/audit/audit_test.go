package audit

import (
	"context"
	"errors"
	"net/netip"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestActions_NamedObjectDotAction(t *testing.T) {
	name := regexp.MustCompile(`^[a-z_]+\.[a-z_]+$`)
	for a, target := range Actions {
		require.Regexp(t, name, a)
		require.NotEmpty(t, target, a)
	}
}

func TestRecord_UnknownActionIsAnError(t *testing.T) {
	err := Record(context.Background(), Event{Action: "member.renamed"})
	require.True(t, errors.Is(err, ErrUnknownAction))
}

func TestRecord_WithoutTransactionWritesNothing(t *testing.T) {
	require.NoError(t, Record(context.Background(), Event{Action: "member.removed", TargetType: TargetMember}))
}

func TestMask(t *testing.T) {
	defer KeepFullIP(false)
	cases := map[string]string{
		"203.0.113.77":          "203.0.113.0",
		"::ffff:203.0.113.77":   "203.0.113.0",
		"2001:db8:abcd:12::1":   "2001:db8:abcd::",
		"2001:db8:abcd:ffff::9": "2001:db8:abcd::",
	}
	for in, want := range cases {
		require.Equal(t, want, Mask(netip.MustParseAddr(in)).String(), in)
	}
	KeepFullIP(true)
	require.Equal(t, "203.0.113.77", Mask(netip.MustParseAddr("203.0.113.77")).String())
}

func TestChangeMap_SecretKeepsNoValue(t *testing.T) {
	m := changeMap([]Change{{Field: "role", Old: "agent", New: "admin"}, {Field: "api_key", Old: "sk-old", New: "sk-new", Secret: true}})
	require.Equal(t, change{Old: "agent", New: "admin"}, m["role"])
	require.Equal(t, change{Changed: true}, m["api_key"])
}

func TestDiffValues(t *testing.T) {
	type s struct {
		Name          string
		DefaultLocale string
		APIKey        string
		Version       int
	}
	ch := DiffValues(s{Name: "A", DefaultLocale: "es", APIKey: "x", Version: 1}, s{Name: "B", DefaultLocale: "es", APIKey: "y", Version: 2},
		[]string{"version"}, "api_key")
	require.Equal(t, []Change{{Field: "api_key", Old: "x", New: "y", Secret: true}, {Field: "name", Old: "A", New: "B"}}, ch)
}

func TestSnake(t *testing.T) {
	for in, want := range map[string]string{"Name": "name", "DefaultLocale": "default_locale", "APIKey": "api_key", "SSOOnly": "sso_only", "BaseURL": "base_url"} {
		require.Equal(t, want, snake(in), in)
	}
}

func TestValue_LongTextIsCut(t *testing.T) {
	long := make([]rune, maxValue+10)
	for i := range long {
		long[i] = 'a'
	}
	require.Len(t, []rune(value(string(long)).(string)), maxValue)
}
