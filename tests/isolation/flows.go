package isolation

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	fjobs "github.com/Olmedo1996/omni/internal/modules/flows/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// isoFlowGraph is a flow that asks a question and ends.
const isoFlowGraph = `{"nodes":[{"id":"start","type":"start","position":{"x":0,"y":0},"data":{}},
 {"id":"ask","type":"question","position":{"x":0,"y":100},"data":{"text":"¿Sí o no?","options":[{"id":"si","title":"Sí"},{"id":"no","title":"No"}]}},
 {"id":"end","type":"end","position":{"x":0,"y":200},"data":{}}],
 "edges":[{"id":"e1","source":"start","source_handle":"next","target":"ask"},{"id":"e2","source":"ask","source_handle":"si","target":"end"},
 {"id":"e3","source":"ask","source_handle":"no","target":"end"}]}`

// flowsModule registers the operations and tables of spec 0063 (flows). A flow of another
// company is one that does not exist; Probar reads only the graph it is sent.
func flowsModule() Module {
	flow := Ref(func(c Company) uuid.UUID { return c.FlowID })
	spare := Ref(func(c Company) uuid.UUID { return c.SpareFlowID })
	conversation := Ref(func(c Company) uuid.UUID { return c.FlowConversationID })
	archived := Ref(func(c Company) uuid.UUID { return c.ArchivedFlowID })
	// A team or a person of another company in a block is an unknown reference, the same as
	// one that does not exist.
	unknown := Rejection{Status: http.StatusUnprocessableEntity, Code: "validation_failed"}
	graphIDs := map[string]Ref{
		"graph.nodes[].data.team_id":           Ref(func(c Company) uuid.UUID { return c.TeamID }),
		"graph.nodes[].data.actions[].team_id": Ref(func(c Company) uuid.UUID { return c.TeamID }),
		"graph.nodes[].data.actions[].user_id": Ref(func(c Company) uuid.UUID { return c.AgentID }),
	}
	graphRejections := map[string]Rejection{"graph.nodes[].data.team_id": unknown,
		"graph.nodes[].data.actions[].team_id": unknown, "graph.nodes[].data.actions[].user_id": unknown}
	// The attacked id goes in the first block, so each property has a graph that starts with
	// the block that reads it.
	withGraph := func(extra map[string]any, first string) func(Company) map[string]any {
		return func(c Company) map[string]any {
			m := map[string]any{"graph": rawJSON(first)}
			for k, v := range extra {
				m[k] = v
			}
			if _, ok := m["name"]; ok {
				m["name"] = c.Mark + " bloques"
			}
			return m
		}
	}
	graphFor := func(extra map[string]any) map[string]func(Company) map[string]any {
		return map[string]func(Company) map[string]any{
			"graph.nodes[].data.team_id":           withGraph(extra, isoHandoffGraph),
			"graph.nodes[].data.actions[].team_id": withGraph(extra, isoActionGraph("set_team")),
			"graph.nodes[].data.actions[].user_id": withGraph(extra, isoActionGraph("assign")),
		}
	}
	return Module{
		Name: "flows",
		Seed: seedFlows,
		Operations: []Operation{
			{ID: "listFlows", Class: Tenant, Plain: map[string]string{"archived": "true"}},
			{ID: "createFlow", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"name": c.Mark + " bienvenida", "graph": rawJSON(isoActionGraph("set_team"))}
			}, BodyFor: graphFor(map[string]any{"name": ""}), BodyIDs: graphIDs, Rejections: graphRejections},
			{ID: "testFlow", Class: Tenant, Body: func(Company) map[string]any {
				return map[string]any{"graph": rawJSON(isoActionGraph("set_team")), "input": map[string]any{"kind": "start"}}
			}, BodyFor: graphFor(map[string]any{"input": map[string]any{"kind": "start"}}), BodyIDs: graphIDs, Rejections: graphRejections,
				ReadOnly: "Probar runs the graph it is sent without a conversation and stores nothing"},
			{ID: "getFlow", Class: Tenant, PathIDs: map[string]Ref{"id": flow}},
			{ID: "updateFlow", Class: Tenant, PathIDs: map[string]Ref{"id": flow}, Body: func(c Company) map[string]any {
				return map[string]any{"version": 1, "name": c.Mark + " cambiado", "graph": rawJSON(isoActionGraph("set_team"))}
			}, BodyFor: graphFor(map[string]any{"version": 1}), BodyIDs: graphIDs, Rejections: graphRejections},
			{ID: "deleteFlow", Class: Tenant, PathIDs: map[string]Ref{"id": spare}},
			{ID: "publishFlow", Class: Tenant, PathIDs: map[string]Ref{"id": flow}, Body: func(Company) map[string]any {
				return map[string]any{"version": 1}
			}},
			{ID: "archiveFlow", Class: Tenant, PathIDs: map[string]Ref{"id": flow}},
			{ID: "restoreFlow", Class: Tenant, PathIDs: map[string]Ref{"id": archived}},
			{ID: "stopConversationFlow", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}},
		},
		Jobs: []Job{
			{Kind: "flows.sweep", Class: SystemJob}, {Kind: "flows.purge_runs", Class: SystemJob},
			// The advance of another company's run finds nothing to move.
			{Kind: "flows.advance", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return fjobs.AdvanceArgs{Tenant: argsTenant, Run: object.FlowRunID, Mark: 7}
			}},
		},
	}
}

// seedFlows gives the company a published flow whose run attends a pending conversation
// that waits for the contact's answer, and a draft flow that never ran.
func seedFlows(e *testkit.Env, c *Company) {
	c.FlowID, c.FlowVersionID, c.FlowRunID, c.FlowConversationID, c.SpareFlowID = id.New(), id.New(), id.New(), id.New(), id.New()
	e.Exec(`INSERT INTO flows (id, tenant_id, name, draft, created_by) VALUES ($1, $2, $3, $4::jsonb, $5)`,
		c.FlowID, c.ID, c.Mark+" flujo", isoFlowGraph, c.AdminID)
	e.Exec(`INSERT INTO flow_versions (id, tenant_id, flow_id, number, name, graph, published_by) VALUES ($1, $2, $3, 1, $4, $5::jsonb, $6)`,
		c.FlowVersionID, c.ID, c.FlowID, c.Mark+" flujo", isoFlowGraph, c.AdminID)
	e.Exec(`UPDATE flows SET published_version_id = $1 WHERE id = $2`, c.FlowVersionID, c.FlowID)
	e.Exec(`INSERT INTO flows (id, tenant_id, name, draft, created_by) VALUES ($1, $2, $3, $4::jsonb, $5)`,
		c.SpareFlowID, c.ID, c.Mark+" borrador", isoFlowGraph, c.AdminID)
	c.ArchivedFlowID = id.New()
	e.Exec(`INSERT INTO flows (id, tenant_id, name, draft, created_by, archived_at) VALUES ($1, $2, $3, $4::jsonb, $5, now())`,
		c.ArchivedFlowID, c.ID, c.Mark+" archivado", isoFlowGraph, c.AdminID)
	contact := id.New()
	e.Exec(`INSERT INTO contacts (id, tenant_id, name, created_by) VALUES ($1, $2, $3, $4)`, contact, c.ID, c.Mark+" answers a flow", c.AdminID)
	e.Exec(`INSERT INTO conversations (id, tenant_id, number, inbox_id, contact_id, status, last_seq, last_incoming_seq)
		VALUES ($1, $2, 63, $3, $4, 'pending', 1, 1)`, c.FlowConversationID, c.ID, c.InboxID, contact)
	e.Exec(`INSERT INTO flow_runs (id, tenant_id, flow_id, version_id, conversation_id, node_id, waiting, wait_until, read_seq, steps, answers)
		VALUES ($1, $2, $3, $4, $5, 'ask', true, now() + interval '1 day', 1, 2, $6::jsonb)`,
		c.FlowRunID, c.ID, c.FlowID, c.FlowVersionID, c.FlowConversationID, `{"area":"`+c.Mark+` ventas"}`)
	e.Exec(`UPDATE conversations SET flow_run_id = $1, flow_name = $2, flow_since = now() WHERE id = $3`,
		c.FlowRunID, c.Mark+" flujo", c.FlowConversationID)
	e.Exec(`INSERT INTO messages (id, tenant_id, conversation_id, seq, direction, kind, body, sender_type, client_message_id, delivery_status)
		VALUES ($1, $2, $3, 1, 'incoming', 'message', $4, 'contact', $5, 'none')`, id.New(), c.ID, c.FlowConversationID, "Sí "+c.Mark, "iso-flow-"+c.Mark)
}

// isoHandoffGraph hands the conversation over to a team in its first block.
const isoHandoffGraph = `{"nodes":[{"id":"hand","type":"handoff","position":{"x":0,"y":100},"data":{}},
 {"id":"start","type":"start","position":{"x":0,"y":0},"data":{}}],
 "edges":[{"id":"e1","source":"start","source_handle":"next","target":"hand"}]}`

// isoActionGraph runs one action of the type in its first block.
func isoActionGraph(action string) string {
	return `{"nodes":[{"id":"act","type":"action","position":{"x":0,"y":100},"data":{"actions":[{"type":"` + action + `"}]}},
 {"id":"start","type":"start","position":{"x":0,"y":0},"data":{}},{"id":"end","type":"end","position":{"x":0,"y":200},"data":{}}],
 "edges":[{"id":"e1","source":"start","source_handle":"next","target":"act"},{"id":"e2","source":"act","source_handle":"next","target":"end"}]}`
}

// rawJSON decodes a JSON object for a body.
func rawJSON(s string) map[string]any {
	var out map[string]any
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		panic(err)
	}
	return out
}
