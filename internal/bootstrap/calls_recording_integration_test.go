//go:build integration

package bootstrap_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/ai/aitest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// webmHead starts every WebM file (the EBML header), so omni takes the parts as one.
var webmHead = []byte("\x1a\x45\xdf\xa3\x9f\x42\x86\x81\x01")

type recordedCall struct {
	ID        string  `json:"id"`
	Status    string  `json:"status"`
	Record    bool    `json:"record"`
	Recording *string `json:"recording"`
}

func (w *callWorld) recorded(c *testkit.Client, id string) recordedCall {
	w.t.Helper()
	return testkit.Decode[recordedCall](w.t, c.Do(http.MethodGet, "/api/v1/calls/"+id, ""), http.StatusOK)
}

func (w *callWorld) part(c *testkit.Client, id string, n int, typ string, data []byte) *httptest.ResponseRecorder {
	w.t.Helper()
	return c.DoRaw(http.MethodPost, "/api/v1/calls/"+id+"/recording/parts/"+strconv.Itoa(n)+"?type="+typ, bytes.NewReader(data), "application/octet-stream")
}

// answered rings call provider and has ana take it.
func (w *callWorld) answered(provider string) string {
	w.t.Helper()
	w.ring(provider)
	id := w.live(w.ana)[0].ID
	require.Equal(w.t, http.StatusOK, w.ana.Do(http.MethodPost, "/api/v1/calls/"+id+"/accept", `{"sdp_answer":"v=0\r\no=- 2 2 IN IP4 127.0.0.1\r\n"}`).Code)
	return id
}

// Spec 0069 part 3: in an inbox that records calls, the browser of who answered sends the
// recording in parts; once the call ends and the browser says it is done, omni joins them into
// one audio, a note of the conversation as the agent's file, and the AI transcribes it. When
// the tab closes before saying it, the sweep joins what arrived; a call with no part ends empty.
func TestCalls_RecordingNoteAndTranscript(t *testing.T) {
	fake := aitest.New()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	_, bucket := withBucket(t)
	w := newCallWorld(t, bucket, func(c *config.Config) { c.AI = config.AI{AllowPrivateNetwork: true, Timeout: 2 * time.Second} })
	p := testkit.Decode[aiProvider](t, w.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"openai_compatible","name":"Fake","base_url":"`+srv.URL+`/v1","api_key":"`+aitest.Key+`"}`), http.StatusCreated)
	m := testkit.Decode[aiModel](t, w.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-whisper","purpose":"audio","price_per_minute":0.006}`), http.StatusCreated)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/ai/settings",
		`{"enabled":true,"models":{"transcription":"`+m.ID+`"},"auto_transcribe":false,"daily_calls_per_user":200,"version":0}`).Code)

	// Recording off: the call is not recorded and takes no part.
	plain := w.answered("wacid.R0")
	require.False(t, w.recorded(w.ana, plain).Record)
	require.Equal(t, "not_recorded", testkit.Code(t, w.part(w.ana, plain, 0, "audio/webm", webmHead), http.StatusConflict))
	w.hangUp("wacid.R0", 5)

	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/call-settings",
		`{"enabled":true,"missed_message":"","use_inbox_hours":false,"callback_permission":false,"permission_text":"","record":true,"transcribe":true,"version":1}`).Code)
	id := w.answered("wacid.R1")
	c := w.recorded(w.ana, id)
	require.True(t, c.Record)
	require.Nil(t, c.Recording)
	require.Equal(t, http.StatusNoContent, w.part(w.ana, id, 0, "audio/webm", webmHead).Code)
	require.Equal(t, http.StatusNoContent, w.part(w.ana, id, 1, "audio/webm", []byte("segundo")).Code)
	require.Equal(t, http.StatusNoContent, w.part(w.ana, id, 1, "audio/webm", []byte("repetido")).Code, "a part sent again is kept once")
	require.Equal(t, "recording_type", testkit.Code(t, w.part(w.ana, id, 2, "audio/ogg", []byte("otro")), http.StatusUnprocessableEntity))
	require.Equal(t, "recording_type", testkit.Code(t, w.part(w.ana, id, 2, "video/mp4", []byte("otro")), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusNotFound, w.part(w.bob, id, 2, "audio/webm", []byte("ajeno")).Code, "only who is in the call records it")
	require.Equal(t, "recording", *w.recorded(w.ana, id).Recording)
	require.Equal(t, "not_recorded", testkit.Code(t, w.ana.Do(http.MethodPost, "/api/v1/calls/"+id+"/recording/finish", ""), http.StatusConflict),
		"the recording ends once the call does")

	w.hangUp("wacid.R1", 30)
	require.Equal(t, http.StatusNoContent, w.part(w.ana, id, 2, "audio/webm", []byte("ultimo")).Code, "the last part arrives after the hang-up")
	require.Equal(t, http.StatusAccepted, w.ana.Do(http.MethodPost, "/api/v1/calls/"+id+"/recording/finish", "").Code)
	require.Equal(t, http.StatusAccepted, w.ana.Do(http.MethodPost, "/api/v1/calls/"+id+"/recording/finish", "").Code)
	waitFor(t, "the recording joined", func() bool { return *w.recorded(w.ana, id).Recording == "done" })
	var file, name, typ string
	var size int
	require.NoError(t, w.e.DB.Pool.QueryRow(t.Context(), `SELECT a.id::text, a.filename, a.content_type, a.size_bytes
		FROM attachments a JOIN messages m ON m.id = a.message_id
		WHERE a.tenant_id = $1 AND m.kind = 'note' AND a.uploaded_by_id = $2`, w.tenant, w.ana.UserID).Scan(&file, &name, &typ, &size))
	require.Equal(t, "audio/webm", typ)
	require.Regexp(t, `^llamada-\d{4}-\d{2}-\d{2}-\d{4}\.weba$`, name)
	require.Equal(t, len(webmHead)+len("segundo")+len("ultimo"), size)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND kind = 'note'`, w.tenant), "one note, however often it is said")
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM call_recording_parts WHERE tenant_id = $1`, w.tenant))
	waitFor(t, "the recording transcribed", func() bool {
		return w.e.Count(`SELECT count(*) FROM ai_readings WHERE tenant_id = $1 AND attachment_id = $2 AND kind = 'transcript' AND status = 'done'`, w.tenant, file) == 1
	})
	require.Equal(t, "not_recorded", testkit.Code(t, w.part(w.ana, plain, 0, "audio/webm", webmHead), http.StatusConflict))

	// The tab closed: the parts that arrived are joined two minutes after the call ended.
	closed := w.answered("wacid.R2")
	require.Equal(t, http.StatusNoContent, w.part(w.ana, closed, 0, "audio/webm", webmHead).Code)
	w.hangUp("wacid.R2", 10)
	w.e.Exec(`UPDATE calls SET ended_at = now() - interval '3 minutes' WHERE id = $1`, closed)
	require.Equal(t, "not_recorded", testkit.Code(t, w.part(w.ana, closed, 1, "audio/webm", []byte("tarde")), http.StatusConflict))
	waitFor(t, "the sweep joins it", func() bool { return *w.recorded(w.ana, closed).Recording == "done" })
	require.Equal(t, 2, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND kind = 'note'`, w.tenant))

	// Nothing was recorded: the browser says it is done and nothing is added.
	empty := w.answered("wacid.R3")
	w.hangUp("wacid.R3", 3)
	require.Equal(t, http.StatusAccepted, w.ana.Do(http.MethodPost, "/api/v1/calls/"+empty+"/recording/finish", "").Code)
	require.Nil(t, w.recorded(w.ana, empty).Recording)
	require.Equal(t, 2, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND kind = 'note'`, w.tenant))
}
