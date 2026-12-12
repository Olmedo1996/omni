package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseIfMatch(t *testing.T) {
	tests := []struct {
		name       string
		header     *string
		wantV      int
		wantStatus int // 0 = no error
		wantCode   string
	}{
		{name: "valid", header: ptr(`"3"`), wantV: 3},
		{name: "valid with spaces", header: ptr(` "12" `), wantV: 12},
		{name: "missing", header: nil, wantStatus: http.StatusPreconditionRequired, wantCode: CodePreconditionRequired},
		{name: "empty", header: ptr(``), wantStatus: http.StatusPreconditionRequired, wantCode: CodePreconditionRequired},
		{name: "no quotes", header: ptr(`3`), wantStatus: http.StatusUnprocessableEntity, wantCode: CodeValidationFailed},
		{name: "weak", header: ptr(`W/"3"`), wantStatus: http.StatusUnprocessableEntity, wantCode: CodeValidationFailed},
		{name: "star", header: ptr(`*`), wantStatus: http.StatusUnprocessableEntity, wantCode: CodeValidationFailed},
		{name: "not a number", header: ptr(`"abc"`), wantStatus: http.StatusUnprocessableEntity, wantCode: CodeValidationFailed},
		{name: "zero", header: ptr(`"0"`), wantStatus: http.StatusUnprocessableEntity, wantCode: CodeValidationFailed},
		{name: "negative", header: ptr(`"-1"`), wantStatus: http.StatusUnprocessableEntity, wantCode: CodeValidationFailed},
		{name: "overflow", header: ptr(`"99999999999999999999"`), wantStatus: http.StatusUnprocessableEntity, wantCode: CodeValidationFailed},
		{name: "list", header: ptr(`"1", "2"`), wantStatus: http.StatusUnprocessableEntity, wantCode: CodeValidationFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPatch, "/x", nil)
			if tt.header != nil {
				r.Header.Set("If-Match", *tt.header)
			}
			v, err := ParseIfMatch(r)
			if tt.wantStatus == 0 {
				if err != nil || v != tt.wantV {
					t.Fatalf("got (%d, %v), want (%d, nil)", v, err, tt.wantV)
				}
				return
			}
			if err == nil || err.Status != tt.wantStatus || err.Code != tt.wantCode {
				t.Fatalf("got %+v, want status %d code %s", err, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

func TestParseIfMatchValue(t *testing.T) {
	if v, err := ParseIfMatchValue(`"5"`); err != nil || v != 5 {
		t.Fatalf("got (%d, %v), want (5, nil)", v, err)
	}
	if _, err := ParseIfMatchValue(""); err == nil || err.Status != http.StatusPreconditionRequired {
		t.Fatalf("empty value: got %+v, want 428", err)
	}
}

func TestSetETag(t *testing.T) {
	w := httptest.NewRecorder()
	SetETag(w, 7)
	if got := w.Header().Get("ETag"); got != `"7"` {
		t.Fatalf("ETag = %q, want %q", got, `"7"`)
	}
}

func TestSecurityHeaders_NoStoreForContacts(t *testing.T) {
	h := SecurityHeaders(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for _, p := range []string{"/api/v1/contacts", "/api/v1/contacts/abc/notes"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q, want no-store", p, got)
		}
	}
}

func ptr(s string) *string { return &s }
