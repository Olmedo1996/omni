package domain_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/campaigns/domain"
)

func TestDraft_ValidateEmail(t *testing.T) {
	ok := domain.Draft{Name: "Novedades", InboxID: uuid.New(), Channel: domain.ChannelEmail,
		TemplateName: "promo", TemplateLang: "es", Variables: map[string]domain.Variable{"1": {Text: "x"}},
		EmailSubject: " Hola {{first_name}} ", EmailBody: "Tu plan {{ attr.plan }} cambia."}.Normalize()
	require.NoError(t, ok.Validate())
	assert.Empty(t, ok.TemplateName, "an email campaign keeps no template")
	assert.Empty(t, ok.Variables)

	bad := ok
	bad.EmailSubject = "Hola {{secret}}"
	bad.EmailBody = strings.Repeat("a", domain.MaxEmailBody+1)
	var ve *domain.ValidationError
	require.ErrorAs(t, bad.Validate(), &ve)
	assert.Len(t, ve.Fields, 2)

	empty := ok
	empty.EmailSubject, empty.EmailBody = "", ""
	require.ErrorAs(t, empty.Validate(), &ve)

	wa := domain.Draft{Name: "x", InboxID: uuid.New(), TemplateName: "t", TemplateLang: "es", EmailSubject: "s"}.Normalize()
	assert.Equal(t, domain.ChannelWhatsApp, wa.Channel)
	assert.Empty(t, wa.EmailSubject, "a WhatsApp campaign keeps no mail")
}

func TestRender(t *testing.T) {
	r := domain.Recipient{Name: ptr("Ana Pérez"), Attributes: map[string]any{"plan": "pro"}}
	out, missing := domain.Render("Hola {{first_name}}, tu plan {{ attr.plan }}.", r)
	assert.Empty(t, missing)
	assert.Equal(t, "Hola Ana, tu plan pro.", out)
	_, missing = domain.Render("Escríbenos a {{email}}", r)
	assert.Equal(t, "email", missing)
	out, missing = domain.Render("Sin campos {nada}", r)
	assert.Empty(t, missing)
	assert.Equal(t, "Sin campos {nada}", out)
}

func TestLeftOutEmail(t *testing.T) {
	assert.Equal(t, domain.ReasonNoEmail, domain.LeftOut(domain.ChannelEmail, domain.ConsentNotRevoked, "unknown", false, false))
	assert.Equal(t, domain.ReasonNoPhone, domain.LeftOut(domain.ChannelWhatsApp, domain.ConsentNotRevoked, "unknown", false, false))
	assert.Equal(t, domain.ReasonRevoked, domain.LeftOut(domain.ChannelEmail, domain.ConsentNotRevoked, "revoked", false, true))
	c := domain.Campaign{Channel: domain.ChannelEmail}
	assert.True(t, c.Reachable(ptr("a@x.test"), nil))
	assert.False(t, c.Reachable(ptr("  "), ptr("+5491100000000")))
}

func TestUnsubscribeToken(t *testing.T) {
	tenant := uuid.New()
	tok, err := domain.NewUnsubscribeToken(bytes.NewReader(bytes.Repeat([]byte{7}, 32)), tenant)
	require.NoError(t, err)
	assert.Len(t, tok, domain.UnsubscribeTokenLen)
	got, err := domain.TokenTenant(tok)
	require.NoError(t, err)
	assert.Equal(t, tenant, got)
	for _, bad := range []string{"", "corto", strings.Repeat("*", domain.UnsubscribeTokenLen), strings.Repeat("A", domain.UnsubscribeTokenLen)} {
		_, err := domain.TokenTenant(bad)
		assert.ErrorIs(t, err, domain.ErrBadToken, bad)
	}
	_, err = domain.NewUnsubscribeToken(bytes.NewReader(nil), tenant)
	assert.Error(t, err)
}
