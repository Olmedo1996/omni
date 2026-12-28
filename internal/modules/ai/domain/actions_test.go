package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func req(kind, field string, value any) ActionRequest {
	b, _ := json.Marshal(value)
	return ActionRequest{Kind: kind, Field: field, Value: b}
}

func TestPermit_OnlyWhatTheSettingsAllow(t *testing.T) {
	a := Actions{
		Labels:         LabelsAction{Enabled: true, Allowed: []string{"facturación"}},
		Priority:       Toggle{Enabled: true},
		ContactFields:  Toggle{Enabled: true},
		ConversationAt: AttributesAction{Enabled: true, Allowed: []string{"pedido"}},
	}.Normalize()
	ok, refused := Permit(a, []ActionRequest{
		req(ActionLabel, "", "Facturación"),
		req(ActionLabel, "", "vip"),
		req(ActionPriority, "", "high"),
		req(ActionPriority, "", "now"),
		req(ActionContact, "email", "marta@example.com"),
	})
	require.Len(t, ok, 3)
	require.Equal(t, "facturación", ok[0].Label)
	require.Equal(t, "high", ok[1].Priority)
	require.Equal(t, "email", ok[2].Field)
	require.Len(t, refused, 2)
	ok, refused = Permit(a, []ActionRequest{
		req(ActionContact, "email", "no es un correo"),
		req(ActionContact, "address", "Calle 1"),
		req(ActionAttribute, "pedido", "A-123"),
		req(ActionAttribute, "otro", "x"),
		req("delete_everything", "", true),
	})
	require.Len(t, ok, 1)
	require.Equal(t, "pedido", ok[0].Field)
	require.Len(t, refused, 4)

	// Nothing is allowed while the action is off, and at most five a turn.
	ok, refused = Permit(Actions{}, []ActionRequest{req(ActionPriority, "", "high")})
	require.Empty(t, ok)
	require.Len(t, refused, 1)
	many := make([]ActionRequest, 7)
	for i := range many {
		many[i] = req(ActionPriority, "", "low")
	}
	ok, refused = Permit(a, many)
	require.Len(t, ok, MaxActionsPerTurn)
	require.Len(t, refused, 2)
}

func TestParseDecision_ActionsTeamResolveAndNote(t *testing.T) {
	d := ParseDecision(`{"action":"reply","text":"Listo","actions":[{"kind":"label","value":"vip"},{"kind":"attribute","key":"pedido","value":12}]}`)
	require.Equal(t, "Listo", d.Text)
	require.Len(t, d.Actions, 2)
	require.Equal(t, "pedido", d.Actions[1].Field)
	require.Equal(t, "12", d.Actions[1].Text())

	d = ParseDecision(`{"action":"handoff","reason":"team","team":2,"note":"Quiere cambiar el plan"}`)
	require.Equal(t, Decision{Handoff: true, Reason: HandoffTeam, Team: 2, Note: "Quiere cambiar el plan"}, d)
	require.Equal(t, HandoffNoAnswer, ParseDecision(`{"action":"handoff","reason":"team"}`).Reason, "a team handoff without a team is a plain one")
	require.True(t, ParseDecision(`{"action":"resolve"}`).Resolve)
}

func TestActionsPrompt_NamesOnlyWhatIsOn(t *testing.T) {
	team := uuid.New()
	a := Actions{
		Labels: LabelsAction{Enabled: true, Allowed: []string{"facturación"}},
		Teams:  TeamsAction{Enabled: true, Allowed: []TeamChoice{{TeamID: team, When: "Si quiere comprar"}}},
	}
	p := ActionsPrompt(a, func(id uuid.UUID) string { return map[uuid.UUID]string{team: "Ventas"}[id] })
	require.Contains(t, p, "facturación")
	require.Contains(t, p, "1. Ventas: Si quiere comprar")
	require.NotContains(t, p, "priority")
	require.NotContains(t, p, team.String(), "the model never sees ids")
	require.Contains(t, p, "\"note\"", "the handoff note is on by default")
	require.Empty(t, ActionsPrompt(Actions{HandoffNote: NoteAction{Off: true}}, nil))
}

func TestAssistantValidate_Actions(t *testing.T) {
	a := DefaultAssistant()
	a.Actions = Actions{Labels: LabelsAction{Enabled: true}, Resolve: ResolveAction{Enabled: true}}
	var ve *ValidationError
	require.True(t, errors.As(a.Validate(), &ve))
	fields := []string{}
	for _, f := range ve.Fields {
		fields = append(fields, f.Field)
	}
	require.Equal(t, "actions.labels,actions.resolve", strings.Join(fields, ","))
}
