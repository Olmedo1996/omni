package bootstrap

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
)

// Spec 0020 §4: what Meta answers decides between retrying, failing with the code and
// leaving the message unknown. The token class needs the database and is covered by the
// integration tests.
func TestWhatsappDeliverer_MapsMetaFailures(t *testing.T) {
	d := whatsappDeliverer{}
	ctx := context.Background()
	code := func(err error) string {
		var pe *conversations.PermanentError
		require.ErrorAs(t, err, &pe)
		require.ErrorIs(t, err, conversations.ErrPermanentDelivery)
		return pe.Code
	}

	retry := d.failure(ctx, conversations.DeliveryRequest{}, 1, &whatsapp.Error{Class: whatsapp.ClassRetry, Status: 429})
	require.NotErrorIs(t, retry, conversations.ErrPermanentDelivery)
	require.NotErrorIs(t, retry, conversations.ErrDeliveryUnknown)

	unknown := d.failure(ctx, conversations.DeliveryRequest{}, 1, &whatsapp.Error{Class: whatsapp.ClassUnknown})
	require.ErrorIs(t, unknown, conversations.ErrDeliveryUnknown)

	require.Equal(t, "131047", code(d.failure(ctx, conversations.DeliveryRequest{}, 1,
		&whatsapp.Error{Class: whatsapp.ClassPermanent, Status: 400, Code: whatsapp.CodeWindowClosed})))
	require.Equal(t, "invalid_recipient", code(d.failure(ctx, conversations.DeliveryRequest{}, 1, whatsapp.ErrBadRecipient)))
	require.Equal(t, "invalid_text", code(d.failure(ctx, conversations.DeliveryRequest{}, 1, whatsapp.ErrBadText)))
	require.Equal(t, "invalid_template", code(d.failure(ctx, conversations.DeliveryRequest{}, 1, whatsapp.ErrBadTemplate)))

	other := errors.New("boom")
	require.Equal(t, other, d.failure(ctx, conversations.DeliveryRequest{}, 1, other))
}

func TestNamedVariables(t *testing.T) {
	require.False(t, namedVariables(nil))
	require.False(t, namedVariables(map[string]string{"1": "a", "2": "b"}))
	require.True(t, namedVariables(map[string]string{"first_name": "Ana"}))
}

// A provider without an outbound adapter fails the message for good, never silently.
func TestProviderDeliverer_UnknownProviderIsPermanent(t *testing.T) {
	_, err := providerDeliverer{}.Deliver(context.Background(), conversations.DeliveryRequest{Provider: "nope"})
	var pe *conversations.PermanentError
	require.ErrorAs(t, err, &pe)
	require.Equal(t, "provider_unavailable", pe.Code)

	id, err := providerDeliverer{"simulator": simulatorDeliverer{}}.Deliver(context.Background(), conversations.DeliveryRequest{Provider: "simulator"})
	require.NoError(t, err)
	require.Contains(t, id, "sim_")
}
