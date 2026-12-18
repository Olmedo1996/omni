package whatsapp_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
)

func TestDownload_ReadsTheFileWithTheToken(t *testing.T) {
	fake, p := healthSetup(t)
	ctx := context.Background()
	fake.AddMedia(whatsapptest.Media{ID: "1234567", MimeType: "image/jpeg; q=1", Body: []byte("JPEGDATA")})

	d, err := p.Graph.Download(ctx, token, "1234567", 1<<20)
	require.NoError(t, err)
	defer func() { _ = d.Body.Close() }()
	body, err := io.ReadAll(d.Body)
	require.NoError(t, err)
	require.Equal(t, "JPEGDATA", string(body))
	require.Equal(t, "image/jpeg", d.MimeType)
	require.EqualValues(t, 8, d.Size)

	var tooLarge *channels.MediaTooLargeError
	_, err = p.Graph.Download(ctx, token, "1234567", 4)
	require.ErrorAs(t, err, &tooLarge)
	require.EqualValues(t, 4, tooLarge.MaxBytes)

	_, err = p.Graph.Download(ctx, token, "7654321", 1<<20)
	require.ErrorIs(t, err, channels.ErrMediaGone, "Meta does not know the id")
	_, err = p.Graph.Download(ctx, token, "../x", 1<<20)
	require.ErrorIs(t, err, channels.ErrMediaGone, "an id that is not safe in a path never leaves")

	fake.AcceptToken(token, false)
	_, err = p.Graph.Download(ctx, token, "1234567", 1<<20)
	e, ok := whatsapp.AsError(err)
	require.True(t, ok)
	require.Equal(t, whatsapp.ClassToken, e.Class, "a refused token is retried, not a missing file")
}

func TestDownload_NeverSendsTheTokenToAnotherHost(t *testing.T) {
	var gotAuth bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization") != ""
		_, _ = w.Write([]byte("x"))
	}))
	t.Cleanup(other.Close)
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"1","mime_type":"image/png","file_size":1,"url":"` + other.URL + `/f"}`))
	}))
	t.Cleanup(graph.Close)

	_, err := whatsapp.NewClient(graph.URL, fakeVers).Download(context.Background(), token, "1", 100)
	require.Error(t, err)
	require.False(t, errors.Is(err, channels.ErrMediaGone))
	require.False(t, gotAuth, "a media URL outside Meta and the configured Graph host gets nothing")
}

func TestUploadAndSendMedia(t *testing.T) {
	fake, p := healthSetup(t)
	ctx := context.Background()
	s := whatsapp.Sender{Graph: p.Graph, PhoneNumberID: phoneID, AccessToken: token}

	pdf := []byte("%PDF-1.7 fake")
	id, err := s.Upload(ctx, channels.OutboundFile{Body: bytes.NewReader(pdf), Filename: "presupuesto.pdf",
		MimeType: "application/pdf", Size: int64(len(pdf))})
	require.NoError(t, err)
	up := fake.Uploads()
	require.Len(t, up, 1)
	require.Equal(t, pdf, up[0].Body)
	require.Equal(t, "application/pdf", up[0].MimeType)
	require.Equal(t, "presupuesto.pdf", up[0].Filename)

	wamid, err := s.SendMedia(ctx, "5491100000001", whatsapp.MediaSend{MediaID: id, MediaType: whatsapp.MediaDocument,
		Filename: "presupuesto.pdf", Caption: "el presupuesto"})
	require.NoError(t, err)
	sent := fake.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, wamid, sent[0].ID)
	require.Equal(t, "document", sent[0].Type)
	require.Equal(t, id, sent[0].MediaID)
	require.Equal(t, "el presupuesto", sent[0].Caption)
	require.Equal(t, "presupuesto.pdf", sent[0].Filename)

	_, err = s.SendMedia(ctx, "5491100000001", whatsapp.MediaSend{MediaID: id, MediaType: whatsapp.MediaAudio, Caption: "no va"})
	require.NoError(t, err)
	require.Empty(t, fake.Sent()[1].Caption, "audio carries no caption")

	_, err = s.Upload(ctx, channels.OutboundFile{Body: bytes.NewReader(pdf), MimeType: "image/png", Size: 6 << 20})
	require.ErrorIs(t, err, whatsapp.ErrBadMedia, "over Meta's 5 MB for images")
}

func TestMediaTypeAndLimits(t *testing.T) {
	for mt, want := range map[string]string{
		"image/jpeg": whatsapp.MediaImage, "image/png": whatsapp.MediaImage, "image/webp": whatsapp.MediaDocument,
		"image/gif": whatsapp.MediaDocument, "audio/ogg": whatsapp.MediaAudio, "audio/mpeg": whatsapp.MediaAudio,
		"audio/wav": whatsapp.MediaDocument, "video/mp4": whatsapp.MediaVideo, "video/webm": whatsapp.MediaDocument,
		"application/zip": whatsapp.MediaDocument,
	} {
		require.Equal(t, want, whatsapp.MediaType(mt), mt)
	}
	require.True(t, whatsapp.Fits("image/jpeg", 5<<20))
	require.False(t, whatsapp.Fits("image/jpeg", 5<<20+1))
	require.True(t, whatsapp.Fits("video/mp4", 16<<20))
	require.False(t, whatsapp.Fits("video/mp4", 16<<20+1))
	require.True(t, whatsapp.Fits("application/pdf", 100<<20))
	require.False(t, whatsapp.Fits("application/pdf", 0))
	require.False(t, whatsapp.TakesCaption(whatsapp.MediaAudio))
	require.True(t, whatsapp.TakesCaption(whatsapp.MediaDocument))
}
