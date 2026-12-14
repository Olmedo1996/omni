package http_test

import (
	"encoding/json"
	"errors"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	inboxeshttp "github.com/Olmedo1996/omni/internal/modules/inboxes/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

func TestToHTTP(t *testing.T) {
	inbox := uuid.New()
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrNotFound, 404, "not_found"},
		{domain.ErrNameTaken, 409, "inbox_name_taken"},
		{domain.ErrArchived, 409, "inbox_archived"},
		{domain.ErrVersionConflict, 409, "version_conflict"},
		{domain.ErrAlreadyActive, 409, "already_active"},
		{domain.ErrExternalIDInUse, 409, "external_id_in_use"},
		{&domain.AlreadyConnectedError{InboxID: inbox}, 409, "already_connected"},
		{domain.ErrInvalidMember, 422, "invalid_member"},
		{domain.ErrLimitReached, 422, "inbox_limit_reached"},
		{domain.ErrCredentialsRejected, 422, "credentials_rejected"},
		{domain.ErrExternalIDMismatch, 422, "external_id_mismatch"},
		{domain.ErrUnknownProvider, 422, "unknown_provider"},
		{domain.ErrProviderUnavailable, 503, "provider_unavailable"},
		{&domain.ValidationError{Fields: []domain.FieldError{{Field: "name", Code: "required"}}}, 422, "validation_failed"},
		{&domain.RateLimitedError{RetryAfter: time.Minute}, 429, "rate_limited"},
		{&domain.CheckTooSoonError{RetryAfter: 30 * time.Second}, 429, "check_too_soon"},
		{domain.ErrStaleConnection, 409, "stale_connection"},
		{errors.New("connection refused to 10.0.0.1"), 503, "service_unavailable"},
		{httpx.NewError(403, "forbidden", ""), 403, "forbidden"},
	}
	for _, tt := range tests {
		var he *httpx.Error
		require.ErrorAs(t, inboxeshttp.ToHTTP(tt.err), &he, tt.code)
		require.Equal(t, tt.status, he.Status, tt.code)
		require.Equal(t, tt.code, he.Code)
	}

	var he *httpx.Error
	require.ErrorAs(t, inboxeshttp.ToHTTP(&domain.CheckTooSoonError{RetryAfter: 30 * time.Second}), &he)
	require.Equal(t, 30*time.Second, he.RetryAfter, "Retry-After says when to try again")
	require.ErrorAs(t, inboxeshttp.ToHTTP(&domain.AlreadyConnectedError{InboxID: inbox}), &he)
	require.Equal(t, map[string]string{"inbox_id": inbox.String()}, he.Meta, "the client learns which inbox")
	require.ErrorAs(t, inboxeshttp.ToHTTP(domain.ErrExternalIDInUse), &he)
	require.Empty(t, he.Meta, "another company's account says nothing more")

	// An internal error is not shown: the 503 hides the cause from the caller.
	require.ErrorAs(t, inboxeshttp.ToHTTP(errors.New("secret detail")), &he)
	require.Empty(t, he.Detail)
}

func TestBodyLimit(t *testing.T) {
	handler := inboxeshttp.BodyLimit(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		var v map[string]any
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
			nethttp.Error(w, "too big", nethttp.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(nethttp.StatusNoContent)
	}))
	small := httptest.NewRecorder()
	handler.ServeHTTP(small, httptest.NewRequest(nethttp.MethodPost, "/", strings.NewReader(`{"a":"b"}`)))
	require.Equal(t, nethttp.StatusNoContent, small.Code)

	big := httptest.NewRecorder()
	body := `{"a":"` + strings.Repeat("x", inboxeshttp.MaxBodyBytes) + `"}`
	handler.ServeHTTP(big, httptest.NewRequest(nethttp.MethodPost, "/", strings.NewReader(body)))
	require.Equal(t, nethttp.StatusRequestEntityTooLarge, big.Code)
}
