package domain_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/campaigns/domain"
)

func ptr(s string) *string { return &s }

func TestDraft_Validate(t *testing.T) {
	ok := domain.Draft{Name: " Rebajas ", InboxID: uuid.New(), TemplateName: "promo_dic", TemplateLang: "es_AR",
		Variables: map[string]domain.Variable{"1": {Field: "first_name"}, "2": {Text: "20%"}}}.Normalize()
	require.NoError(t, ok.Validate())
	assert.Equal(t, "Rebajas", ok.Name)
	assert.Equal(t, domain.DefaultRate, ok.RatePerMinute)
	assert.Equal(t, domain.ConsentGranted, ok.ConsentMode)

	bad := ok
	bad.Variables = map[string]domain.Variable{"1": {Field: "secret"}, "2": {Text: "a", Field: "name"}, "3": {}}
	bad.RatePerMinute = 601
	bad.TemplateLang = "spanish"
	var ve *domain.ValidationError
	require.ErrorAs(t, bad.Validate(), &ve)
	assert.Len(t, ve.Fields, 5)

	attr := ok
	attr.Variables = map[string]domain.Variable{"1": {Field: "attr.plan"}}
	assert.NoError(t, attr.Validate())
}

func TestFill(t *testing.T) {
	vars := map[string]domain.Variable{"1": {Field: "first_name"}, "2": {Text: " 20% "}, "3": {Field: "attr.plan"}}
	got, missing := domain.Fill(vars, domain.Recipient{Name: ptr("Ana María Pérez"), Attributes: map[string]any{"plan": "oro"}})
	assert.Empty(t, missing)
	assert.Equal(t, map[string]string{"1": "Ana", "2": "20%", "3": "oro"}, got)

	_, missing = domain.Fill(vars, domain.Recipient{Name: ptr("Ana"), Attributes: map[string]any{}})
	assert.Equal(t, "attr.plan", missing, "a blank variable is never sent")

	got, missing = domain.Fill(map[string]domain.Variable{"1": {Field: "attr.n"}}, domain.Recipient{Attributes: map[string]any{"n": 3.0}})
	assert.Empty(t, missing)
	assert.Equal(t, "3", got["1"])
}

func TestLeftOut(t *testing.T) {
	assert.Equal(t, domain.ReasonBlocked, domain.LeftOut(domain.ChannelWhatsApp, domain.ConsentNotRevoked, "granted", true, true))
	assert.Equal(t, domain.ReasonRevoked, domain.LeftOut(domain.ChannelWhatsApp, domain.ConsentNotRevoked, "revoked", false, true), "an unsubscribed contact never receives one")
	assert.Equal(t, domain.ReasonNoConsent, domain.LeftOut(domain.ChannelWhatsApp, domain.ConsentGranted, "unknown", false, true))
	assert.Equal(t, "", domain.LeftOut(domain.ChannelWhatsApp, domain.ConsentNotRevoked, "unknown", false, true))
	assert.Equal(t, domain.ReasonNoPhone, domain.LeftOut(domain.ChannelWhatsApp, domain.ConsentGranted, "granted", false, false))
	assert.Equal(t, "", domain.LeftOut(domain.ChannelWhatsApp, domain.ConsentGranted, "granted", false, true))
}

func TestKeywords(t *testing.T) {
	k := domain.DefaultKeywords().Normalize()
	assert.Equal(t, "revoked", k.Match("¡Baja!"))
	assert.Equal(t, "revoked", k.Match("  stop. "))
	assert.Equal(t, "granted", k.Match("Alta"))
	assert.Equal(t, "", k.Match("no quiero que me den de baja"), "only the whole message counts")
	assert.Equal(t, "", k.Match("hola"))

	n := domain.Keywords{OptOut: []string{" baja ", "BAJA", "", "Cancelación"}, OptIn: []string{"alta"}}.Normalize()
	assert.Equal(t, []string{"BAJA", "CANCELACION"}, n.OptOut)
	require.NoError(t, n.Validate())

	dup := domain.Keywords{OptOut: []string{"SI"}, OptIn: []string{"SI"}}.Normalize()
	assert.Error(t, dup.Validate())
}

func TestStatus(t *testing.T) {
	assert.True(t, domain.StatusRunning.CanPause())
	assert.False(t, domain.StatusPaused.CanPause())
	assert.True(t, domain.StatusPaused.CanResume())
	assert.False(t, domain.StatusDraft.CanCancel())
	assert.False(t, domain.StatusCompleted.CanCancel())
	assert.True(t, domain.StatusScheduled.CanCancel())
}
