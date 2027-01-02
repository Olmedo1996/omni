//go:build integration

package bootstrap_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// Spec 0085: once a day the company deletes its resolved conversations and its files older
// than its retention, except in conversations with the keep tag.
func TestRetention_DeletesWhatIsOlder(t *testing.T) {
	w := newAutomationWorld(t)

	old := w.write("r1", "hola")
	kept := w.write("r2", "hola")
	recent := w.write("r3", "hola")
	withFile := w.write("r4", "mando la factura")
	for _, c := range []string{old, kept} {
		w.e.Exec(`UPDATE conversations SET status = 'resolved', resolved_at = now() - interval '400 days' WHERE id = $1`, c)
	}
	w.e.Exec(`UPDATE conversations SET status = 'resolved', resolved_at = now() - interval '10 days' WHERE id = $1`, recent)
	w.e.Exec(`INSERT INTO conversation_tags (tenant_id, conversation_id, tag) VALUES ($1, $2, 'legal')`, w.tenant, kept)
	// A file of the contact from two months ago, and one from today.
	var msg string
	require.NoError(t, w.e.DB.Pool.QueryRow(t.Context(), `SELECT id::text FROM messages WHERE conversation_id = $1`, withFile).Scan(&msg))
	w.e.Exec(`INSERT INTO attachments (id, tenant_id, conversation_id, message_id, position, uploaded_by_type, kind, filename, content_type, size_bytes, status, created_at)
		VALUES ($1, $2, $3, $4, 0, 'provider', 'document', 'factura.pdf', 'application/pdf', 10, 'ready', now() - interval '60 days')`,
		uuid.NewString(), w.tenant, withFile, msg)
	fresh := w.write("r4", "otra")
	var freshMsg string
	require.NoError(t, w.e.DB.Pool.QueryRow(t.Context(), `SELECT id::text FROM messages WHERE conversation_id = $1 AND body = 'otra'`, fresh).Scan(&freshMsg))
	w.e.Exec(`INSERT INTO attachments (id, tenant_id, conversation_id, message_id, position, uploaded_by_type, kind, filename, content_type, size_bytes, status)
		VALUES ($1, $2, $3, $4, 0, 'provider', 'image', 'foto.jpg', 'image/jpeg', 10, 'ready')`, uuid.NewString(), w.tenant, fresh, freshMsg)

	// Off until saved; out of range refused; the preview counts and changes nothing.
	got := testkit.Decode[struct {
		ConversationsDays *int `json:"conversations_days"`
		Version           int  `json:"version"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/privacy/retention", ""), http.StatusOK)
	assert.Nil(t, got.ConversationsDays)
	assert.Equal(t, "out_of_range", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/privacy/retention",
		`{"conversations_days":10,"files_days":null,"keep_tag":"","version":0}`), http.StatusUnprocessableEntity))
	preview := testkit.Decode[struct {
		Conversations int `json:"conversations"`
		Files         int `json:"files"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/privacy/retention/preview",
		`{"conversations_days":365,"files_days":30,"keep_tag":"Legal","version":0}`), http.StatusOK)
	assert.Equal(t, 1, preview.Conversations)
	assert.Equal(t, 1, preview.Files)
	assert.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodGet, "/api/v1/privacy/retention", "").Code)

	testkit.Decode[map[string]any](t, w.admin.Do(http.MethodPut, "/api/v1/privacy/retention",
		`{"conversations_days":365,"files_days":30,"keep_tag":"Legal","version":0}`), http.StatusOK)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'privacy.retention_changed'`, w.tenant))

	w.e.Exec(`INSERT INTO river_job (kind, args, max_attempts) VALUES ('privacy.retention', '{}', 1)`)
	w.wait("retention ran", func() bool {
		return w.e.Count(`SELECT count(*) FROM retention_settings WHERE tenant_id = $1 AND last_run_at IS NOT NULL`, w.tenant) == 1 &&
			w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'privacy.retention' AND state NOT IN ('completed', 'discarded', 'cancelled')`) == 0
	})

	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1`, old), "resolved over a year ago goes")
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1`, old))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1`, kept), "the keep tag keeps it")
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1`, recent))
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM attachments WHERE message_id = $1`, msg), "the old file goes")
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND 'retention' = ANY(redactions)`, msg), "its message says why")
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM attachments WHERE message_id = $1`, freshMsg), "today's file stays")
	// The run when the leader starts can come in before or beside this one and take part of it
	// (SKIP LOCKED); a run that deletes nothing records zeros and no event. So the runs' events,
	// added up, say what went.
	ran := func(field string) int {
		return w.e.Count(`SELECT coalesce(sum((changes->$2->>'new')::int), 0)::int FROM audit_events
			WHERE tenant_id = $1 AND action = 'privacy.retention_ran' AND actor_type = 'system'`, w.tenant, field)
	}
	assert.Equal(t, 1, ran("conversations"))
	assert.Equal(t, 1, ran("messages_without_files"))
}
