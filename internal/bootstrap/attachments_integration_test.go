//go:build integration

package bootstrap_test

import (
	"bytes"
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/samplefiles"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/storage/storagetest"
)

// withBucket points attachments at an in-memory S3 server.
func withBucket(t *testing.T) (*storagetest.S3, func(*config.Config)) {
	t.Helper()
	s3 := storagetest.New("omni")
	srv := httptest.NewServer(s3)
	t.Cleanup(srv.Close)
	return s3, func(c *config.Config) {
		c.Storage = config.Storage{
			Endpoint: srv.URL, Bucket: "omni", AccessKey: "test", SecretKey: "test", ForcePathStyle: true,
			MaxBytes: config.DefaultAttachmentsMaxMB << 20,
		}
	}
}

// Spec 0029 §11: a picture a customer sends on WhatsApp is downloaded into the bucket
// and its message has no made-up text; a ZIP, which the inbox does not take by default,
// is recorded and never downloaded; a shared place keeps its coordinates and name.
func TestWhatsApp_IncomingFilesAndPlaces(t *testing.T) {
	s3, bucket := withBucket(t)
	w := newWhatsApp(t, bucket)
	now := time.Now().UTC().Truncate(time.Second)

	pic, _ := samplefiles.For(samplefiles.Image)
	w.meta.AddMedia(whatsapptest.Media{ID: "m-pic", MimeType: pic.MimeType, Body: pic.Body})
	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.PIC", From: "5491100000001",
		Name: "Ana", Type: "image", MediaID: "m-pic", MimeType: pic.MimeType, At: now}}, nil))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND provider_message_id = 'wamid.PIC'
		AND content_type = 'image' AND body = ''`, w.tenant))
	waitFor(t, "picture downloaded", func() bool {
		return w.e.Count(`SELECT count(*) FROM attachments a JOIN messages m ON m.id = a.message_id
			WHERE a.tenant_id = $1 AND m.provider_message_id = 'wamid.PIC' AND a.status = 'ready'
			AND a.kind = 'image' AND a.content_type = 'image/png' AND a.size_bytes = $2`, w.tenant, len(pic.Body)) == 1
	})
	keys := s3.Keys()
	require.Len(t, keys, 1)
	got, _ := s3.Object(keys[0])
	require.True(t, bytes.Equal(pic.Body, got))
	var preview string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT last_message_preview FROM conversations
		WHERE tenant_id = $1`, w.tenant).Scan(&preview))
	require.Equal(t, "image", preview)

	zip, _ := samplefiles.For(samplefiles.Archive)
	w.meta.AddMedia(whatsapptest.Media{ID: "m-zip", MimeType: zip.MimeType, Filename: zip.Filename, Body: zip.Body})
	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.ZIP", From: "5491100000001",
		Type: "document", MediaID: "m-zip", MimeType: zip.MimeType, Filename: zip.Filename, At: now}}, nil))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM attachments a JOIN messages m ON m.id = a.message_id
		WHERE a.tenant_id = $1 AND m.provider_message_id = 'wamid.ZIP' AND a.status = 'failed'
		AND a.failure_reason = 'kind_not_accepted' AND a.filename = 'fotos.zip'`, w.tenant))
	require.Len(t, s3.Keys(), 1, "a file the inbox does not take is never downloaded")

	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.LOC", From: "5491100000001",
		Type: "location", Latitude: -34.6037, Longitude: -58.3816, Place: "Obelisco", Address: "Av. 9 de Julio", At: now}}, nil))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND provider_message_id = 'wamid.LOC'
		AND content_type = 'location' AND body = 'Obelisco, Av. 9 de Julio' AND location_latitude = -34.6037 AND location_longitude = -58.3816
		AND location_name = 'Obelisco' AND location_address = 'Av. 9 de Julio'`, w.tenant))
}
