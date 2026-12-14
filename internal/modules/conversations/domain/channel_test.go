package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

func TestWindowAt(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	ago := func(d time.Duration) *time.Time { x := now.Add(-d); return &x }

	require.Equal(t, domain.WindowNone, domain.WindowAt(0, ago(time.Hour), now).State, "no window on the channel")
	require.Equal(t, domain.WindowClosed, domain.WindowAt(day, nil, now).State, "the contact never wrote")

	w := domain.WindowAt(day, ago(23*time.Hour), now)
	require.Equal(t, domain.WindowOpen, w.State)
	require.Equal(t, now.Add(time.Hour), *w.ClosesAt)

	require.Equal(t, domain.WindowClosed, domain.WindowAt(day, ago(day), now).State, "closes exactly at 24 hours")
	require.Nil(t, domain.WindowAt(day, ago(25*time.Hour), now).ClosesAt)
}

func TestTemplateRequest_Validate(t *testing.T) {
	ok := domain.TemplateRequest{Name: "order_ready", Language: "es_AR", Variables: map[string]string{"1": "Ana"}}
	require.NoError(t, ok.Validate())
	require.NoError(t, domain.TemplateRequest{Name: "hello", Language: "en"}.Validate())

	for name, tr := range map[string]domain.TemplateRequest{
		"upper name":   {Name: "Order", Language: "es"},
		"bad language": {Name: "order", Language: "spanish!"},
	} {
		require.ErrorIs(t, tr.Validate(), domain.ErrInvalidMessage, name)
	}

	many := map[string]string{}
	for i := range domain.MaxTemplateVariables + 1 {
		many[strings.Repeat("v", i+1)] = "x"
	}
	for name, vars := range map[string]map[string]string{
		"too many":  many,
		"blank":     {"1": " "},
		"too long":  {"1": strings.Repeat("a", domain.MaxTemplateValueLen+1)},
		"bad key":   {"First Name": "Ana"},
		"empty key": {"": "Ana"},
	} {
		require.ErrorIs(t, domain.TemplateRequest{Name: "order", Language: "es", Variables: vars}.Validate(), domain.ErrTemplateVariables, name)
	}
}
