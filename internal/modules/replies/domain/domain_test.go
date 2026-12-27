package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/replies/domain"
)

func TestRenderReplacesKnownVariablesOnce(t *testing.T) {
	v := domain.NewValues("Ana María López", "", "+54 11", "Diego Olmedo", "Soporte", "42")
	out, missing := domain.Render("Hola {{contact.first_name}} ({{ contact.last_name }}), soy {{agent.first_name}} de {{inbox.name}} #{{conversation.number}}. {{contact.email}}", v)
	require.Equal(t, "Hola Ana (María López), soy Diego de Soporte #42. {{contact.email}}", out)
	require.Equal(t, []string{"contact.email"}, missing)
}

func TestRenderKeepsValuesAsPlainText(t *testing.T) {
	v := domain.NewValues("{{agent.name}} **x**", "", "", "Diego", "", "1")
	out, missing := domain.Render("{{contact.name}} {{contact.name}}", v)
	require.Equal(t, "{{agent.name}} **x** {{agent.name}} **x**", out)
	require.Empty(t, missing)
}

func TestRenderLeavesUnknownPlaceholders(t *testing.T) {
	out, missing := domain.Render("{{ nope }} {{contact.phone}}", domain.Values{})
	require.Equal(t, "{{ nope }} {{contact.phone}}", out)
	require.Equal(t, []string{"contact.phone"}, missing)
}

func TestCheckVariables(t *testing.T) {
	require.Empty(t, domain.CheckVariables("Hola {{contact.name}}"))
	require.Equal(t, "contact.age", domain.CheckVariables("{{contact.name}} {{contact.age}}"))
	require.Equal(t, []string{"contact.name", "agent.name"}, domain.UsedVariables("{{contact.name}} {{agent.name}} {{contact.name}}"))
}

func TestNewReplyFields(t *testing.T) {
	f, err := domain.NewReplyFields("  Horario ", " Horario ", "Abrimos a las 9 {{contact.first_name}}\n\n", nil)
	require.NoError(t, err)
	require.Equal(t, domain.ReplyFields{Shortcut: "horario", Title: "Horario", Body: "Abrimos a las 9 {{contact.first_name}}"}, f)

	_, err = domain.NewReplyFields("con espacio", "", strings.Repeat("a", domain.MaxBodyLen+1), nil)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, []domain.FieldError{{Field: "shortcut", Code: "invalid"}, {Field: "title", Code: "required"}, {Field: "body", Code: "too_long"}}, ve.Fields)

	_, err = domain.NewReplyFields("ok", "T", "{{contact.age}}", nil)
	require.ErrorIs(t, err, domain.ErrUnknownVariable)
}

func TestNewActions(t *testing.T) {
	team := uuid.New()
	acts, err := domain.NewActions([]domain.Action{
		{Type: domain.ActionSendMessage, Body: "Hola {{contact.name}} ", Tags: []string{"ignored"}},
		{Type: domain.ActionAddTags, Tags: []string{" Envío ", "envío", ""}},
		{Type: domain.ActionSetTeam, TeamID: &team},
		{Type: domain.ActionAssign, To: domain.AssignMe},
		{Type: domain.ActionResolve},
	})
	require.NoError(t, err)
	require.Equal(t, domain.Action{Type: domain.ActionSendMessage, Body: "Hola {{contact.name}}"}, acts[0])
	require.Equal(t, []string{"envío"}, acts[1].Tags)
	teams, users := domain.References(acts)
	require.Equal(t, []uuid.UUID{team}, teams)
	require.Empty(t, users)

	bad := map[string][]domain.Action{
		"empty":            nil,
		"resolve not last": {{Type: domain.ActionResolve}, {Type: domain.ActionAddNote, Body: "x"}},
		"two messages":     {{Type: domain.ActionSendMessage, Body: "a"}, {Type: domain.ActionSendMessage, Body: "b"}},
		"bad priority":     {{Type: domain.ActionSetPriority, Priority: "p1"}},
		"user without id":  {{Type: domain.ActionAssign, To: domain.AssignUser}},
		"unknown type":     {{Type: "snooze"}},
		"no tags":          {{Type: domain.ActionAddTags}},
		"long tag":         {{Type: domain.ActionRemoveTags, Tags: []string{strings.Repeat("x", domain.MaxTagLen+1)}}},
	}
	for name, in := range bad {
		_, err := domain.NewActions(in)
		var ve *domain.ValidationError
		require.True(t, errors.Is(err, domain.ErrInvalidAction) || errors.As(err, &ve), name)
	}
	eleven := make([]domain.Action, domain.MaxActions+1)
	for i := range eleven {
		eleven[i] = domain.Action{Type: domain.ActionSetPriority, Priority: "low"}
	}
	_, err = domain.NewActions(eleven)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)

	_, err = domain.NewActions([]domain.Action{{Type: domain.ActionAddNote, Body: "{{x.y}}"}})
	require.ErrorIs(t, err, domain.ErrUnknownVariable)
}

func TestActionsRoundTrip(t *testing.T) {
	u := uuid.New()
	in := []domain.Action{{Type: domain.ActionAssign, To: domain.AssignUser, UserID: &u}, {Type: domain.ActionSetTeam}}
	b, err := domain.EncodeActions(in)
	require.NoError(t, err)
	require.JSONEq(t, `[{"type":"assign","to":"user","user_id":"`+u.String()+`"},{"type":"set_team"}]`, string(b))
	out, err := domain.DecodeActions(b)
	require.NoError(t, err)
	require.Equal(t, in, out)
}
