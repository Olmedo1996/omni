package isolation

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// searchModule registers the operations of spec 0032 (search). It owns no table. Every
// query searches the mark of the other company: a leak would show its text in the answer.
// A foreign inbox or agent in a filter is ignored as if it did not exist (an empty list).
func searchModule() Module {
	inbox := Ref(func(c Company) uuid.UUID { return c.InboxID })
	agent := Ref(func(c Company) uuid.UUID { return c.AgentID })
	emptyList := Rejection{Status: http.StatusOK}
	plain := map[string]string{"q": markB, "cursor": "", "limit": "10"}
	return Module{
		Name: "search",
		Seed: seedSearch,
		Operations: []Operation{
			{ID: "searchOverview", Class: Tenant, Plain: map[string]string{"q": markB, "types": "messages", "limit": "5"}},
			{ID: "searchMessages", Class: Tenant,
				PathIDs: map[string]Ref{"inbox_ids": inbox, "agent_id": agent},
				Plain: merge(plain, map[string]string{"since": "2000-01-01T00:00:00Z", "until": "2100-01-01T00:00:00Z",
					"from": "note", "status": "open"}),
				Rejections: map[string]Rejection{"inbox_ids": emptyList, "agent_id": emptyList}},
			{ID: "searchConversations", Class: Tenant,
				PathIDs: map[string]Ref{"inbox_ids": inbox},
				Plain: merge(plain, map[string]string{"since": "2000-01-01T00:00:00Z", "until": "2100-01-01T00:00:00Z",
					"status": "open"}),
				Rejections: map[string]Rejection{"inbox_ids": emptyList}},
			{ID: "searchContacts", Class: Tenant, Plain: plain},
		},
	}
}

// seedSearch adds a note with the company's mark to its conversation, so a search for the
// mark finds it in the company and only there.
func seedSearch(e *testkit.Env, c *Company) {
	e.Exec(`INSERT INTO messages (id, tenant_id, conversation_id, seq, direction, kind, body, sender_type, sender_id, client_message_id)
		VALUES ($1, $2, $3, 900, 'outgoing', 'note', $4, 'user', $5, 'iso-search')`,
		id.New(), c.ID, c.ConversationID, c.Mark+" nota de búsqueda", c.AgentID)
}

func merge(a, b map[string]string) map[string]string {
	out := make(map[string]string, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}
