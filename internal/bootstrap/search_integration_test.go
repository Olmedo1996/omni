//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type searchMessage struct {
	ID                 string `json:"id"`
	ConversationID     string `json:"conversation_id"`
	ConversationNumber int64  `json:"conversation_number"`
	Kind               string `json:"kind"`
	SenderType         string `json:"sender_type"`
	ContactName        string `json:"contact_name"`
	Snippet            struct {
		Text   string `json:"text"`
		Ranges []struct {
			Start int `json:"start"`
			End   int `json:"end"`
		} `json:"ranges"`
	} `json:"snippet"`
}

type searchConversation struct {
	ID     string `json:"id"`
	Number int64  `json:"number"`
}

type searchContact struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Email         string `json:"email"`
	Conversations int64  `json:"conversations"`
}

type page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

func searchPath(kind, q string, extra ...string) string {
	v := url.Values{"q": {q}}
	for i := 0; i+1 < len(extra); i += 2 {
		v.Add(extra[i], extra[i+1])
	}
	if kind == "" {
		return "/api/v1/search?" + v.Encode()
	}
	return "/api/v1/search/" + kind + "?" + v.Encode()
}

func searchMessages(t *testing.T, c *testkit.Client, q string, extra ...string) page[searchMessage] {
	t.Helper()
	return testkit.Decode[page[searchMessage]](t, c.Do(http.MethodGet, searchPath("messages", q, extra...), ""), http.StatusOK)
}

func searchConversations(t *testing.T, c *testkit.Client, q string) page[searchConversation] {
	t.Helper()
	return testkit.Decode[page[searchConversation]](t, c.Do(http.MethodGet, searchPath("conversations", q), ""), http.StatusOK)
}

func searchContacts(t *testing.T, c *testkit.Client, q string) page[searchContact] {
	t.Helper()
	return testkit.Decode[page[searchContact]](t, c.Do(http.MethodGet, searchPath("contacts", q), ""), http.StatusOK)
}

// Spec 0032 §12: words in any order, without accents or case, the last one as a prefix,
// quoted phrases, notes, the exact number, contacts by name, email and phone, and the
// inboxes of the person.
func TestSearch_FindsWhatThePersonMaySee(t *testing.T) {
	w := newAutomationWorld(t)
	conv := w.write("c1", "Hola, mi pedido es el 4412 y la Facturación llegó")
	w.write("c2", "Otra cosa sin relación")
	require.Equal(t, http.StatusCreated, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"note","body":"Nota interna sobre el reembolso","client_message_id":"n1"}`).Code)
	w.e.Exec(`UPDATE contacts SET name = 'José Pérez', email = 'jose@example.com', phone = '+595981123456'
		WHERE id = (SELECT contact_id FROM conversations WHERE id = $1)`, conv)
	number := int64(w.e.Count(`SELECT number FROM conversations WHERE id = $1`, conv))

	t.Run("messages", func(t *testing.T) {
		got := searchMessages(t, w.admin, "4412 pedido")
		require.Len(t, got.Items, 1)
		m := got.Items[0]
		assert.Equal(t, conv, m.ConversationID)
		assert.Equal(t, number, m.ConversationNumber)
		assert.Equal(t, "José Pérez", m.ContactName)
		var marked []string
		for _, r := range m.Snippet.Ranges {
			marked = append(marked, string([]rune(m.Snippet.Text)[r.Start:r.End]))
		}
		assert.ElementsMatch(t, []string{"pedido", "4412"}, marked)

		for _, q := range []string{"facturacion", "FACTU", "facturacion lleg", `"es el 4412"`} {
			assert.Len(t, searchMessages(t, w.admin, q).Items, 1, q)
		}
		assert.Empty(t, searchMessages(t, w.admin, `"el es 4412"`).Items, "quoted words keep their order")
		assert.Empty(t, searchMessages(t, w.admin, "pedido inexistente").Items, "every word must be there")
	})

	t.Run("notes and filters", func(t *testing.T) {
		got := searchMessages(t, w.admin, "reembolso")
		require.Len(t, got.Items, 1)
		assert.Equal(t, "note", got.Items[0].Kind)
		assert.Empty(t, searchMessages(t, w.admin, "reembolso", "from", "contact").Items)
		assert.Len(t, searchMessages(t, w.admin, "reembolso", "from", "note").Items, 1)
		assert.Len(t, searchMessages(t, w.admin, "pedido", "status", "open").Items, 1)
		assert.Empty(t, searchMessages(t, w.admin, "pedido", "status", "resolved").Items)
		future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
		assert.Empty(t, searchMessages(t, w.admin, "pedido", "since", future).Items)
		rec := w.admin.Do(http.MethodGet, searchPath("messages", "pedido", "from", "robot"), "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, "an unknown sender")
	})

	t.Run("conversations", func(t *testing.T) {
		got := searchConversations(t, w.admin, "#"+strconv.FormatInt(number, 10))
		require.NotEmpty(t, got.Items)
		assert.Equal(t, conv, got.Items[0].ID, "the exact number comes first")
		for _, q := range []string{"jose", "PEREZ", "0981 123 456", "jose@example"} {
			got := searchConversations(t, w.admin, q)
			require.Len(t, got.Items, 1, q)
			assert.Equal(t, conv, got.Items[0].ID, q)
		}
	})

	t.Run("contacts", func(t *testing.T) {
		for _, q := range []string{"jose@example.com", "981 123 456", "pérez", "+595981123456"} {
			got := searchContacts(t, w.admin, q)
			require.Len(t, got.Items, 1, q)
			assert.Equal(t, "José Pérez", got.Items[0].Name, q)
			assert.Equal(t, int64(1), got.Items[0].Conversations, q)
		}
	})

	t.Run("an agent only finds the inboxes they are in", func(t *testing.T) {
		assert.Empty(t, searchMessages(t, w.ana, "pedido").Items)
		assert.Empty(t, searchConversations(t, w.ana, "#"+strconv.FormatInt(number, 10)).Items)
		contacts := searchContacts(t, w.ana, "jose")
		require.Len(t, contacts.Items, 1, "contacts are not per inbox, like their list")
		assert.Equal(t, int64(0), contacts.Items[0].Conversations, "only conversations the agent may see are counted")

		require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox+"/members", `{"user_ids":["`+w.ana.UserID.String()+`"]}`).Code)
		assert.Len(t, searchMessages(t, w.ana, "pedido").Items, 1)
		assert.Len(t, searchMessages(t, w.ana, "reembolso").Items, 1, "notes too, as in the conversation")
	})

	t.Run("overview and errors", func(t *testing.T) {
		o := testkit.Decode[struct {
			Messages      *page[searchMessage]      `json:"messages"`
			Conversations *page[searchConversation] `json:"conversations"`
			Contacts      *page[searchContact]      `json:"contacts"`
		}](t, w.admin.Do(http.MethodGet, searchPath("", "jose", "types", "contacts", "types", "conversations"), ""), http.StatusOK)
		assert.Nil(t, o.Messages, "a kind not asked for is absent")
		require.NotNil(t, o.Contacts)
		require.NotNil(t, o.Conversations)
		assert.Len(t, o.Contacts.Items, 1)
		assert.Len(t, o.Conversations.Items, 1)

		rec := w.admin.Do(http.MethodGet, searchPath("messages", "a"), "")
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Contains(t, rec.Body.String(), "query_too_short")
		rec = w.admin.Do(http.MethodGet, searchPath("messages", "pedido", "cursor", "@@@"), "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})
}

// Pages follow each other without repeating or losing a result.
func TestSearch_Pages(t *testing.T) {
	w := newAutomationWorld(t)
	conv := w.write("c1", "inicio")
	for i := range 7 {
		require.Equal(t, http.StatusCreated, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
			`{"kind":"note","body":"comprobante número `+strconv.Itoa(i)+`","client_message_id":"p`+strconv.Itoa(i)+`"}`).Code)
	}
	seen := map[string]bool{}
	cursor := ""
	for range 4 {
		extra := []string{"limit", "3"}
		if cursor != "" {
			extra = append(extra, "cursor", cursor)
		}
		got := searchMessages(t, w.admin, "comprobante", extra...)
		for _, m := range got.Items {
			require.False(t, seen[m.ID], "repeated %s", m.ID)
			seen[m.ID] = true
		}
		if got.NextCursor == nil {
			break
		}
		cursor = *got.NextCursor
	}
	assert.Len(t, seen, 7)
}

// A query over the time limit is an error, never an empty list, and in the overview it only
// takes its own kind (§4).
func TestSearch_TimeoutIsVisible(t *testing.T) {
	w := newAutomationWorld(t)
	w.e.Cfg.SearchTimeout = 600 * time.Millisecond
	w.e.Build()
	admin := w.e.Login("admin@example.com")
	admin.Activate(w.tenant)
	w.write("c1", "pedido 4412")

	// Another transaction holds the messages table: the search waits on the lock until its
	// statement timeout.
	ctx := context.Background()
	lock, err := w.e.DB.Pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = lock.Rollback(ctx) }()
	_, err = lock.Exec(ctx, `LOCK TABLE messages IN ACCESS EXCLUSIVE MODE`)
	require.NoError(t, err)

	rec := admin.Do(http.MethodGet, searchPath("messages", "pedido"), "")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), "search_timeout")

	body := admin.Do(http.MethodGet, searchPath("", "pedido"), "").Body.String()
	assert.Contains(t, body, `"error":"search_timeout"`)
	assert.Equal(t, 1, strings.Count(body, "search_timeout"), "only the messages section: %s", body)
}

// The search of messages uses its GIN index (§11): the expression of the query is the one
// of the index, with the company first.
func TestSearch_MessagesUseTheIndex(t *testing.T) {
	w := newAutomationWorld(t)
	e, tenant := w.e, w.tenant
	conv := w.write("c1", "inicio")
	// Enough rows of the company for the planner to prefer the GIN index to reading them all.
	e.Exec(`INSERT INTO messages (id, tenant_id, conversation_id, seq, direction, kind, body, sender_type)
		SELECT gen_random_uuid(), $1, $2, 1000 + g, 'incoming', 'message', 'palabra número ' || g, 'contact'
		FROM generate_series(1, 20000) g`, tenant, conv)
	e.Exec(`ANALYZE messages`)
	plan := func() string {
		ctx := context.Background()
		tx, err := e.DB.Pool.Begin(ctx)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback(ctx) }()
		rows, err := tx.Query(ctx, `EXPLAIN SELECT id FROM messages
			WHERE tenant_id = $1 AND omni_search_vector(body) @@ to_tsquery('simple'::regconfig, omni_unaccent(lower('pedido & 4412:*')))`, tenant)
		require.NoError(t, err)
		defer rows.Close()
		var b strings.Builder
		for rows.Next() {
			var line string
			require.NoError(t, rows.Scan(&line))
			b.WriteString(line + "\n")
		}
		return b.String()
	}
	got := plan()
	assert.Contains(t, got, "messages_search", got)
	assert.NotContains(t, got, "Seq Scan on messages", got)
}
