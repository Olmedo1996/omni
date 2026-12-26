package telegram_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
)

func TestParseEditedMessage(t *testing.T) {
	fake := telegramtest.New()
	from := telegramtest.From{ID: 42, FirstName: "Ana"}
	sent := time.Now().Add(-time.Minute).Truncate(time.Second)
	at := sent.Add(30 * time.Second)

	evs, err := telegram.Parse(fake.EditedUpdate(from, 7, "hola, corregido", sent, at))
	require.NoError(t, err)
	require.Len(t, evs, 1)
	ev := evs[0]
	require.Equal(t, channels.KindEdit, ev.Kind)
	require.Equal(t, "42:7", ev.MessageID)
	require.Equal(t, "42", ev.ContactRef)
	require.Equal(t, "hola, corregido", ev.Text)
	require.True(t, ev.OccurredAt.Equal(at))

	// A second change of the same message is its own receipt; the same change is the same one.
	again, err := telegram.Parse(fake.EditedUpdate(from, 7, "hola, corregido", sent, at))
	require.NoError(t, err)
	require.Equal(t, ev.EventID, again[0].EventID)
	later, err := telegram.Parse(fake.EditedUpdate(from, 7, "otra vez", sent, at.Add(time.Second)))
	require.NoError(t, err)
	require.NotEqual(t, ev.EventID, later[0].EventID)

	// An edit without text (a photo swapped, a caption removed) is dropped.
	none, err := telegram.Parse(fake.EditedUpdate(from, 7, "", sent, at))
	require.NoError(t, err)
	require.Empty(t, none)
}

func TestEditAndDeleteSent(t *testing.T) {
	ctx := context.Background()
	fake, p := setup(t)
	s := telegram.Sender{API: p.API, Token: bot.Token}
	ref, err := s.SendText(ctx, "42", "hola")
	require.NoError(t, err)

	require.NoError(t, s.EditText(ctx, ref, "hola, Ana"))
	edits := fake.Edits()
	require.Len(t, edits, 1)
	require.Equal(t, "hola, Ana", edits[0].Text)
	require.ErrorIs(t, s.EditText(ctx, ref, "hola, Ana"), telegram.ErrNotChanged)
	require.ErrorIs(t, s.EditText(ctx, "nope", "x"), telegram.ErrBadRecipient)

	fake.RefuseChanges(true)
	err = s.DeleteMessage(ctx, ref)
	e, ok := telegram.AsError(err)
	require.True(t, ok)
	require.Equal(t, telegram.FailureCannotChange, e.Code)
	fake.RefuseChanges(false)

	require.NoError(t, s.DeleteMessage(ctx, ref))
	require.True(t, fake.Deleted(42, 1))
	require.ErrorIs(t, s.DeleteMessage(ctx, ref), telegram.ErrNotChanged)
}
