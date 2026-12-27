package telegram_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
)

// Spec 0062: options go as an inline keyboard, a tap comes back as a message with the
// button's text and data, and the webhook's answer stops the app from waiting.
func TestOptions_KeyboardTapAndAnswer(t *testing.T) {
	ctx := context.Background()
	fake, p := setup(t)
	s := telegram.Sender{API: p.API, Token: bot.Token, Keyboard: []telegram.Button{{Text: "Ventas", Data: "o:x:1"}, {Text: "Pagos", Data: "o:x:2"}}}
	_, err := s.SendText(ctx, "42", "¿Qué necesitas?")
	require.NoError(t, err)
	sent := fake.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, []telegramtest.Button{{Text: "Ventas", Data: "o:x:1"}, {Text: "Pagos", Data: "o:x:2"}}, sent[0].Keyboard)

	bad := telegram.Sender{API: p.API, Token: bot.Token, Keyboard: []telegram.Button{{Text: "x", Data: strings.Repeat("a", 65)}}}
	_, err = bad.SendText(ctx, "42", "x")
	require.ErrorIs(t, err, telegram.ErrBadKeyboard)

	now := time.Now().UTC().Truncate(time.Second)
	evs, err := telegram.ParseAt(fake.Tap(telegramtest.From{ID: 42, FirstName: "Ana"}, sent[0], "o:x:2"), now)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	ev := evs[0]
	require.Equal(t, channels.KindMessage, ev.Kind)
	require.Equal(t, "Pagos", ev.Text)
	require.Equal(t, "o:x:2", ev.OptionRef)
	require.Equal(t, "42", ev.ContactRef)
	require.True(t, strings.HasPrefix(ev.EventID, "cb:"))
	require.True(t, ev.OccurredAt.Equal(now))

	var answer map[string]string
	require.NoError(t, json.Unmarshal(telegram.Adapter{}.WebhookAnswer(evs), &answer))
	require.Equal(t, "answerCallbackQuery", answer["method"])
	require.Equal(t, strings.TrimPrefix(ev.EventID, "cb:"), answer["callback_query_id"])
	require.Nil(t, telegram.Adapter{}.WebhookAnswer(nil))

	// A tap whose data no button has is dropped.
	none, err := telegram.ParseAt(fake.Tap(telegramtest.From{ID: 42, FirstName: "Ana"}, sent[0], "other"), now)
	require.NoError(t, err)
	require.Empty(t, none)
	require.Contains(t, telegram.AllowedUpdates, "callback_query")
}
