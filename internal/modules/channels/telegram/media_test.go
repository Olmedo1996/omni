package telegram_test

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
)

func TestDownload_ReadsTheCustomersFile(t *testing.T) {
	fake, p := setup(t)
	ctx := context.Background()
	fake.AddFile(telegramtest.File{ID: "AgAD-file_1", Body: []byte("OggS voice")})
	fake.AddFile(telegramtest.File{ID: "huge", Body: []byte("x"), TooBig: true})

	d, err := p.API.Download(ctx, bot.Token, "AgAD-file_1", 1<<20)
	require.NoError(t, err)
	body, err := io.ReadAll(d.Body)
	require.NoError(t, err)
	require.NoError(t, d.Body.Close())
	require.Equal(t, "OggS voice", string(body))
	require.EqualValues(t, 10, d.Size)

	var tooLarge *channels.MediaTooLargeError
	_, err = p.API.Download(ctx, bot.Token, "AgAD-file_1", 4)
	require.ErrorAs(t, err, &tooLarge)
	require.EqualValues(t, 4, tooLarge.MaxBytes)

	_, err = p.API.Download(ctx, bot.Token, "huge", 1<<30)
	require.ErrorAs(t, err, &tooLarge, "Telegram's own 20 MB limit")
	require.EqualValues(t, telegram.MaxDownloadBytes, tooLarge.MaxBytes)

	_, err = p.API.Download(ctx, bot.Token, "unknown", 1<<20)
	require.ErrorIs(t, err, channels.ErrMediaGone)
	_, err = p.API.Download(ctx, bot.Token, "../etc", 1<<20)
	require.ErrorIs(t, err, channels.ErrMediaGone)

	fake.Revoke(bot.Token, true)
	_, err = p.API.Download(ctx, bot.Token, "AgAD-file_1", 1<<20)
	e, ok := telegram.AsError(err)
	require.True(t, ok)
	require.Equal(t, telegram.ClassToken, e.Class)
}

func TestSendFile_PicksTheMethodAndKeepsTheCaption(t *testing.T) {
	fake, s := sender(t)
	ctx := context.Background()
	file := func(mt string, body []byte) channels.OutboundFile {
		return channels.OutboundFile{Body: bytes.NewReader(body), Filename: "f", MimeType: mt, Size: int64(len(body))}
	}

	id, err := s.SendFile(ctx, "42", file("image/jpeg", []byte("JPEG")), "mirá")
	require.NoError(t, err)
	require.Equal(t, "42:1", id)
	for _, c := range []struct{ mime, method string }{
		{"video/mp4", "sendVideo"}, {"audio/mpeg", "sendAudio"}, {"audio/ogg", "sendVoice"},
		{"application/pdf", "sendDocument"}, {"image/heic", "sendDocument"}, {"video/webm", "sendDocument"},
	} {
		_, err := s.SendFile(ctx, "42", file(c.mime, []byte("data")), "")
		require.NoError(t, err, c.mime)
		sent := fake.Sent()
		require.Equal(t, c.method, sent[len(sent)-1].Method, c.mime)
	}
	sent := fake.Sent()
	require.Equal(t, "sendPhoto", sent[0].Method)
	require.Equal(t, "mirá", sent[0].Caption)
	require.Equal(t, []byte("JPEG"), sent[0].File)
	require.Equal(t, "image/jpeg", sent[0].MimeType)
	require.Empty(t, sent[1].Caption)

	_, err = s.SendFile(ctx, "42", channels.OutboundFile{Body: bytes.NewReader(nil), MimeType: "image/png", Size: telegram.MaxUploadBytes + 1}, "")
	require.ErrorIs(t, err, telegram.ErrBadMedia)
	_, err = s.SendFile(ctx, "x", file("image/png", []byte("p")), "")
	require.ErrorIs(t, err, telegram.ErrBadRecipient)

	fake.Block(42, true)
	_, err = s.SendFile(ctx, "42", file("image/png", []byte("p")), "")
	e, ok := telegram.AsError(err)
	require.True(t, ok)
	require.Equal(t, telegram.FailureBlocked, e.Code)
}
