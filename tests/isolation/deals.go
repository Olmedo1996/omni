package isolation

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// dealsModule registers the operations and tables of spec 0060 (sales pipeline). A foreign
// contact, conversation, pipeline, stage or owner in a body reads as one that does not exist:
// 422; the deals of a foreign contact or conversation are an empty list, like a missing one.
func dealsModule() Module {
	pipeline := Ref(func(c Company) uuid.UUID { return c.PipelineID })
	stage := Ref(func(c Company) uuid.UUID { return c.StageID })
	deal := Ref(func(c Company) uuid.UUID { return c.DealID })
	spare := Ref(func(c Company) uuid.UUID { return c.SpareDealID })
	contact := Ref(func(c Company) uuid.UUID { return c.ContactID })
	conversation := Ref(func(c Company) uuid.UUID { return c.ConversationID })
	owner := Ref(func(c Company) uuid.UUID { return c.AdminID })
	invalid := Rejection{Status: http.StatusUnprocessableEntity, Code: "validation_failed"}
	empty := Rejection{Status: http.StatusOK}
	board := map[string]string{"mine": "false", "q": ""}
	return Module{
		Name: "deals",
		Seed: seedDeals,
		Operations: []Operation{
			{ID: "listPipelines", Class: Tenant, Plain: map[string]string{"archived": "true"}},
			{ID: "createPipeline", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"name": c.Mark + " renovaciones", "currency": "USD"}
			}},
			{ID: "getPipeline", Class: Tenant, PathIDs: map[string]Ref{"id": pipeline}},
			{ID: "updatePipeline", Class: Tenant, PathIDs: map[string]Ref{"id": pipeline}, Body: func(c Company) map[string]any {
				return map[string]any{"name": c.Mark + " ventas", "currency": "ARS", "archived": false, "version": 1}
			}},
			// The stage ids of the body are matched against the pipeline of the path: a foreign
			// one is a stage that is not in it.
			{ID: "setPipelineStages", Class: Tenant, PathIDs: map[string]Ref{"id": pipeline},
				BodyIDs: map[string]Ref{"stages[].id": stage}, Rejections: map[string]Rejection{"stages[].id": invalid}, Body: func(c Company) map[string]any {
					return map[string]any{"version": 1, "stages": []map[string]any{
						{"id": c.StageID.String(), "name": c.Mark + " nuevo", "kind": "open", "probability": 20},
						{"id": c.WonStageID.String(), "name": "Ganada", "kind": "won"},
						{"id": c.LostStageID.String(), "name": "Perdida", "kind": "lost"},
					}}
				}},
			{ID: "getPipelineBoard", Class: Tenant, PathIDs: map[string]Ref{"id": pipeline}, Plain: board},
			{ID: "getPipelineReport", Class: Tenant, PathIDs: map[string]Ref{"id": pipeline}, Plain: map[string]string{"days": "30"}},
			{ID: "listStageDeals", Class: Tenant, PathIDs: map[string]Ref{"stage": stage},
				Plain: map[string]string{"mine": "false", "q": "", "cursor": "", "limit": "10"}},
			{ID: "createDeal", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"title": c.Mark + " oportunidad", "pipeline_id": c.PipelineID.String(), "stage_id": c.StageID.String(),
					"contact_id": c.ContactID.String(), "conversation_id": c.ConversationID.String(), "owner_id": c.AdminID.String(),
					"amount_cents": 1000}
			}, BodyIDs: map[string]Ref{"pipeline_id": pipeline, "stage_id": stage, "contact_id": contact, "conversation_id": conversation, "owner_id": owner},
				Rejections: map[string]Rejection{"pipeline_id": invalid, "stage_id": invalid, "contact_id": invalid, "conversation_id": invalid, "owner_id": invalid}},
			{ID: "getDeal", Class: Tenant, PathIDs: map[string]Ref{"id": deal}},
			{ID: "updateDeal", Class: Tenant, PathIDs: map[string]Ref{"id": deal}, BodyIDs: map[string]Ref{"owner_id": owner},
				Rejections: map[string]Rejection{"owner_id": invalid}, Body: func(c Company) map[string]any {
					return map[string]any{"title": c.Mark + " cambiada", "amount_cents": 2000, "expected_close_on": nil, "notes": "",
						"owner_id": c.AdminID.String(), "version": 1}
				}},
			{ID: "deleteDeal", Class: Tenant, PathIDs: map[string]Ref{"id": spare}, Plain: map[string]string{"version": "1"}},
			{ID: "moveDeal", Class: Tenant, PathIDs: map[string]Ref{"id": deal}, BodyIDs: map[string]Ref{"stage_id": stage, "before_id": spare, "after_id": spare},
				// A neighbour that is not in the column is refused before anything moves.
				Rejections: map[string]Rejection{"stage_id": invalid, "before_id": invalid, "after_id": invalid},
				Body: func(c Company) map[string]any {
					return map[string]any{"stage_id": c.StageID.String(), "before_id": c.SpareDealID.String(), "after_id": c.SpareDealID.String(), "version": 1}
				}},
			{ID: "listDealEvents", Class: Tenant, PathIDs: map[string]Ref{"id": deal}},
			{ID: "listContactDeals", Class: Tenant, PathIDs: map[string]Ref{"id": contact}, Rejections: map[string]Rejection{"id": empty}},
			{ID: "listConversationDeals", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}, Rejections: map[string]Rejection{"id": empty}},
		},
	}
}

// seedDeals gives the company its default pipeline with an open, a won and a lost stage, a
// deal of its contact from its conversation with its history, and a spare deal.
func seedDeals(e *testkit.Env, c *Company) {
	c.PipelineID, c.StageID, c.WonStageID, c.LostStageID, c.DealID, c.SpareDealID = id.New(), id.New(), id.New(), id.New(), id.New(), id.New()
	e.Exec(`INSERT INTO pipelines (id, tenant_id, name, currency, is_default) VALUES ($1, $2, $3, 'USD', true)`, c.PipelineID, c.ID, c.Mark+" ventas")
	for i, s := range []struct {
		id         uuid.UUID
		kind       string
		probabilty int
	}{{c.StageID, "open", 10}, {c.WonStageID, "won", 100}, {c.LostStageID, "lost", 0}} {
		e.Exec(`INSERT INTO pipeline_stages (id, tenant_id, pipeline_id, name, kind, probability, position) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			s.id, c.ID, c.PipelineID, c.Mark+" "+s.kind, s.kind, s.probabilty, i)
	}
	e.Exec(`INSERT INTO deals (id, tenant_id, pipeline_id, stage_id, title, contact_id, conversation_id, owner_id, amount_cents, notes, position, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 50000, $9, 1024, $8)`,
		c.DealID, c.ID, c.PipelineID, c.StageID, c.Mark+" oportunidad", c.ContactID, c.ConversationID, c.AdminID, c.Mark+" notas")
	e.Exec(`INSERT INTO deals (id, tenant_id, pipeline_id, stage_id, title, contact_id, position) VALUES ($1, $2, $3, $4, $5, $6, 2048)`,
		c.SpareDealID, c.ID, c.PipelineID, c.StageID, c.Mark+" otra", c.ContactID)
	e.Exec(`INSERT INTO deal_events (id, tenant_id, deal_id, kind, to_stage, actor_id) VALUES ($1, $2, $3, 'created', $4, $5)`,
		id.New(), c.ID, c.DealID, c.StageID, c.AdminID)
}
