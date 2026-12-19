package storage_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/storage"
)

func TestDisposition(t *testing.T) {
	require.Equal(t, "inline", storage.Disposition("inline", ""))
	require.Equal(t, "attachment; filename=factura.pdf", storage.Disposition("attachment", "factura.pdf"))
	require.Equal(t, "inline; filename*=utf-8''a%C3%B1o.png", storage.Disposition("inline", "año.png"))
	// Quotes and line breaks in a name never break the header.
	got := storage.Disposition("attachment", "a\"b\r\nc.txt")
	require.NotContains(t, got, "\r")
	require.NotContains(t, got, "\n")
}

func TestStatusCode(t *testing.T) {
	require.Equal(t, http.StatusNotFound, storage.StatusCode(storage.ErrNotFound))
	require.Equal(t, http.StatusServiceUnavailable, storage.StatusCode(errors.New("timeout")))
}

func TestNew(t *testing.T) {
	_, err := storage.New(storage.Config{})
	require.Error(t, err)

	s, err := storage.New(storage.Config{Endpoint: "http://localhost:9000", AccessKey: "a", SecretKey: "b", Bucket: "x", ForcePathStyle: true})
	require.NoError(t, err)
	require.False(t, s.CanPresign())

	s, err = storage.New(storage.Config{Endpoint: "http://s3:9000", PublicEndpoint: "http://localhost:9000", AccessKey: "a", SecretKey: "b", Bucket: "x", ForcePathStyle: true})
	require.NoError(t, err)
	require.True(t, s.CanPresign())
}

func TestPresignGetUsesThePublicEndpoint(t *testing.T) {
	s, err := storage.New(storage.Config{Endpoint: "http://s3:9000", PublicEndpoint: "http://localhost:9000", AccessKey: "a", SecretKey: "b", Bucket: "x", ForcePathStyle: true})
	require.NoError(t, err)
	u, err := s.PresignGet(t.Context(), "t/1/a/2", "image/png", storage.Disposition("inline", "f.png"), 5*time.Minute)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(u, "http://localhost:9000/x/t/1/a/2?"), u)
	require.Contains(t, u, "X-Amz-Expires=300")
	require.Contains(t, u, "response-content-type=image%2Fpng")
}
