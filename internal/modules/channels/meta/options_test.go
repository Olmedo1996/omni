package meta_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/meta"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta/metatest"
)

// Spec 0062: options go as quick replies, and a tap carries the payload.
func TestOptions_QuickReplies(t *testing.T) {
	fake, c := world(t)
	s := meta.Sender{Client: c, Channel: meta.Messenger, AccountID: page.ID, Token: pageToken}
	_, err := s.SendQuickReplies(context.Background(), "555000111", "¿Qué necesitas?",
		[]meta.QuickReply{{Payload: "o:a:1", Title: "Ventas"}, {Payload: "o:a:2", Title: "Pagos"}})
	require.NoError(t, err)
	sent := fake.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, []metatest.QuickReply{{Title: "Ventas", Payload: "o:a:1"}, {Title: "Pagos", Payload: "o:a:2"}}, sent[0].QuickReplies)

	_, err = s.SendQuickReplies(context.Background(), "555000111", "x", []meta.QuickReply{{Payload: "o:a:1", Title: "un título demasiado largo"}})
	require.ErrorIs(t, err, meta.ErrBadQuickReplies)

	evs, err := meta.Parse(meta.Messenger, metatest.Inbound(page, metatest.Message{From: "555000111", MID: "m_q", Text: "Pagos", QuickReply: "o:a:2"}))
	require.NoError(t, err)
	require.Len(t, evs, 1)
	require.Equal(t, "Pagos", evs[0].Text)
	require.Equal(t, "o:a:2", evs[0].OptionRef)
}
