package telegram_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

func TestCheckHealth_ReportsTheWebhookAndItsDeliveries(t *testing.T) {
	fake, p := setup(t)
	ctx := context.Background()
	a := account(t, p, bot.Token)
	const url = "https://omni.example/webhooks/telegram/tok"
	require.NoError(t, p.RegisterWebhook(ctx, a, url))

	r, err := p.CheckHealth(ctx, a, url)
	require.NoError(t, err)
	require.False(t, r.WebhookMoved)
	require.Nil(t, r.DeliveryErrorAt)
	require.Equal(t, map[string]string{telegram.DetailPendingUpdates: "0", telegram.DetailWebhook: telegram.WebhookMatches,
		telegram.ConfigBotUsername: "omni_dev_bot"}, r.Details)

	// Telegram failing to deliver, with updates piling up.
	at := time.Now().Add(-10 * time.Minute).Truncate(time.Second).UTC()
	fake.SetHookError(bot.ID, telegramtest.HookError{LastErrorAt: at, Pending: 7})
	r, err = p.CheckHealth(ctx, a, url)
	require.NoError(t, err)
	require.NotNil(t, r.DeliveryErrorAt)
	require.True(t, r.DeliveryErrorAt.Equal(at))
	require.Equal(t, "7", r.Details[telegram.DetailPendingUpdates])

	// A webhook registered before reactions is registered again with them, same secret.
	before, _ := fake.Webhook(bot.ID)
	fake.SetAllowedUpdates(bot.ID, []string{"message"})
	r, err = p.CheckHealth(ctx, a, url)
	require.NoError(t, err)
	require.False(t, r.WebhookMoved)
	after, _ := fake.Webhook(bot.ID)
	require.Equal(t, telegram.AllowedUpdates, after.AllowedUpdates)
	require.Equal(t, before.Secret, after.Secret)
	require.Equal(t, url, after.URL)

	// One registered before edits (spec 0055) too.
	fake.SetAllowedUpdates(bot.ID, []string{"message", "message_reaction"})
	_, err = p.CheckHealth(ctx, a, url)
	require.NoError(t, err)
	after, _ = fake.Webhook(bot.ID)
	require.Equal(t, telegram.AllowedUpdates, after.AllowedUpdates)

	// Someone pointed the bot elsewhere: the other URL is never reported, only that it moved.
	fake.MoveWebhook(bot.ID, "https://elsewhere.example/hook")
	r, err = p.CheckHealth(ctx, a, url)
	require.NoError(t, err)
	require.True(t, r.WebhookMoved)
	require.Equal(t, telegram.WebhookOther, r.Details[telegram.DetailWebhook])
	for _, v := range r.Details {
		require.NotContains(t, v, "elsewhere")
	}

	// No webhook at all is moved too.
	fake.MoveWebhook(bot.ID, "")
	r, err = p.CheckHealth(ctx, a, url)
	require.NoError(t, err)
	require.True(t, r.WebhookMoved)
	require.Equal(t, telegram.WebhookNone, r.Details[telegram.DetailWebhook])
}

func TestCheckHealth_RevokedTokenIsRejectedAndDownIsUnavailable(t *testing.T) {
	fake, p := setup(t)
	ctx := context.Background()
	a := account(t, p, bot.Token)
	fake.Revoke(bot.Token, true)
	_, err := p.CheckHealth(ctx, a, "https://omni.example/webhooks/telegram/tok")
	require.ErrorIs(t, err, integrations.ErrRejected)

	down := telegram.Provider{API: telegram.NewClient("http://127.0.0.1:1")}
	_, err = down.CheckHealth(ctx, account(t, down, bot.Token), "https://omni.example/webhooks/telegram/tok")
	require.ErrorIs(t, err, integrations.ErrUnavailable)
}
