package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

func TestBodyVariables(t *testing.T) {
	require.Equal(t, []string{"1", "2", "10"}, domain.BodyVariables("{{2}} {{ 10 }} {{1}} {{2}}", false))
	require.Equal(t, []string{"name", "order"}, domain.BodyVariables("{{name}} {{order}} {{name}}", true))
	require.Empty(t, domain.BodyVariables("no variables", false))
}

func TestTemplate_Render(t *testing.T) {
	pos := domain.Template{Body: "Hola {{1}}, pedido {{2}}. {{1}}", Variables: []string{"1", "2"}}
	out, ok := pos.Render(map[string]string{"1": "Ana", "2": "#42"})
	require.True(t, ok)
	require.Equal(t, "Hola Ana, pedido #42. Ana", out)

	named := domain.Template{Body: "Hi {{first_name}}", Named: true, Variables: []string{"first_name"}}
	out, ok = named.Render(map[string]string{"first_name": "Leo"})
	require.True(t, ok)
	require.Equal(t, "Hi Leo", out)

	for name, vals := range map[string]map[string]string{
		"missing":  {"1": "Ana"},
		"extra":    {"1": "Ana", "2": "x", "3": "y"},
		"blank":    {"1": "Ana", "2": "  "},
		"too long": {"1": "Ana", "2": strings.Repeat("a", domain.MaxTemplateValueLen+1)},
		"unknown":  {"1": "Ana", "x": "y"},
	} {
		_, ok := pos.Render(vals)
		require.False(t, ok, name)
	}
}
