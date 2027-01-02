//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type wcSurvey struct {
	ID      string `json:"id"`
	Open    bool   `json:"open"`
	Rating  *int   `json:"rating"`
	Comment string `json:"comment"`
}

type wcSurveyThread struct {
	Messages []struct {
		ID     string    `json:"id"`
		Body   string    `json:"body"`
		Survey *wcSurvey `json:"survey"`
	} `json:"messages"`
}

// Spec 0079 §12: on the web chat the survey shows as a card in the chat, without the link
// line; the visitor rates it there, changes the rating, cannot rate another conversation's
// survey, and cannot rate once it closed.
func TestWidgetCSAT_CardInTheChat(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	w := newWebchat(t, e, "Acme", "admin@example.com")
	testkit.Decode[map[string]any](t, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/csat",
		`{"enabled":true,"message":"¿Cómo te atendimos?","window_days":7,"tag_rule":"none","tags":[],"version":0}`), http.StatusOK)

	v := w.visitor()
	sent := v.send(uuid.New(), "hola, tengo una duda")
	require.NotNil(t, sent.ConversationID)
	conv := *sent.ConversationID
	reply(t, w.admin, conv, "message", "te ayudamos", "r1")
	resolveConversation(t, w.admin, conv)
	require.Eventually(t, func() bool {
		return e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND sender_label = 'csat'`, conv) == 1
	}, 20*time.Second, 50*time.Millisecond, "the survey went")

	find := func() (string, string, *wcSurvey) {
		th := testkit.Decode[wcSurveyThread](t, v.do(http.MethodGet, "/widget/v1/conversation", ""), http.StatusOK)
		for _, m := range th.Messages {
			if m.Survey != nil {
				return m.ID, m.Body, m.Survey
			}
		}
		return "", "", nil
	}
	_, body, sv := find()
	require.NotNil(t, sv, "the survey's message carries the card")
	assert.Equal(t, "¿Cómo te atendimos?", body, "the link line gives way to the card")
	assert.True(t, sv.Open)
	assert.Nil(t, sv.Rating)

	// Rating, then a change with a comment.
	path := "/widget/v1/surveys/" + sv.ID
	assert.Equal(t, http.StatusUnprocessableEntity, v.do(http.MethodPut, path, `{"rating":6}`).Code)
	got := testkit.Decode[wcSurvey](t, v.do(http.MethodPut, path, `{"rating":2}`), http.StatusOK)
	require.NotNil(t, got.Rating)
	assert.Equal(t, 2, *got.Rating)
	b, err := json.Marshal(map[string]any{"rating": 5, "comment": "Muy rápidos"})
	require.NoError(t, err)
	got = testkit.Decode[wcSurvey](t, v.do(http.MethodPut, path, string(b)), http.StatusOK)
	assert.Equal(t, 5, *got.Rating)
	assert.Equal(t, "Muy rápidos", got.Comment)
	_, _, sv = find()
	require.NotNil(t, sv.Rating)
	assert.Equal(t, 5, *sv.Rating, "the thread shows the answer")
	assert.Equal(t, 1, e.Count(`SELECT count(*) FROM csat_responses r JOIN csat_surveys s ON s.id = r.survey_id
		WHERE s.conversation_id = $1 AND r.rating = 5 AND r.comment = 'Muy rápidos'`, conv))
	assert.Equal(t, 2, e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'csat_received'`, conv))

	// Another visitor of the same widget cannot answer it.
	other := w.visitor()
	other.send(uuid.New(), "otra persona")
	assert.Equal(t, http.StatusNotFound, other.do(http.MethodPut, path, `{"rating":1}`).Code)
	assert.Equal(t, http.StatusNotFound, v.do(http.MethodPut, "/widget/v1/surveys/"+uuid.NewString(), `{"rating":1}`).Code)

	// Closed: refused, and the card says so.
	e.Exec(`UPDATE csat_surveys SET expires_at = now() - interval '1 minute' WHERE id = $1`, sv.ID)
	assert.Equal(t, "survey_closed", testkit.Code(t, v.do(http.MethodPut, path, `{"rating":1}`), http.StatusConflict))
	_, _, sv = find()
	assert.False(t, sv.Open)
	assert.False(t, strings.Contains(body, "/survey/"))
}
