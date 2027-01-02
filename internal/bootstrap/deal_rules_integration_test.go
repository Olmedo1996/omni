//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// Spec 0077 §12: a deal of a conversation that moves to Ganada runs the rule of that stage on
// its conversation, a move to another stage does not, and a deal without a conversation runs
// none; every change of a deal reaches the webhooks that hear it.
func TestDeals_StageRulesAndWebhooks(t *testing.T) {
	w := newAutomationWorld(t, func(c *config.Config) { c.Webhooks.AllowPrivateNetwork = true })
	rcv := newReceiver(t)
	testkit.Decode[webhookSecret](t, w.admin.Do(http.MethodPost, "/api/v1/webhooks",
		`{"name":"CRM","url":"`+rcv.srv.URL+`/hook","events":["deal.created","deal.updated","deal.stage_changed","deal.won","deal.lost","deal.reopened","deal.deleted"],"inbox_ids":["`+w.inbox+`"]}`), http.StatusCreated)

	p := testkit.Decode[struct {
		Items []pipelineOut `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/pipelines", ""), http.StatusOK).Items[0]
	qualified, won, lost := p.Stages[1], p.Stages[4], p.Stages[5]
	require.Equal(t, "won", won.Kind)

	// deal_stage only goes with its event.
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/automations", `{"name":"Mal","event":"conversation_created",
		"conditions":{"match":"all","conditions":[{"field":"deal_stage","op":"in","values":["`+won.ID+`"]}]},"actions":[{"type":"add_tags","tags":["x"]}]}`).Code)
	rule := w.rule(`{"name":"Venta ganada","event":"deal_stage_changed",
		"conditions":{"match":"all","conditions":[{"field":"deal_stage","op":"in","values":["` + won.ID + `"]}]},
		"actions":[{"type":"add_tags","tags":["cliente"]},{"type":"add_note","body":"Venta cerrada: dar la bienvenida."}]}`)

	conv := w.write("c1", "quiero el plan anual")
	deal := testkit.Decode[dealOut](t, w.ana.Do(http.MethodPost, "/api/v1/deals",
		fmt.Sprintf(`{"title":"Plan anual","conversation_id":%q,"amount_cents":50000}`, conv)), http.StatusCreated)
	w.wait("deal.created reached the webhook filtered by inbox", func() bool { return len(rcv.of("deal.created")) == 1 })

	// To Calificado: the rule does not hold.
	deal = testkit.Decode[dealOut](t, w.ana.Do(http.MethodPost, "/api/v1/deals/"+deal.ID+"/move",
		fmt.Sprintf(`{"stage_id":%q,"version":%d}`, qualified.ID, deal.Version)), http.StatusOK)
	w.wait("the move was evaluated", func() bool { return w.outcomes(rule)["no_match"] == 1 })
	w.wait("deal.stage_changed", func() bool { return len(rcv.of("deal.stage_changed")) == 1 })
	var moved struct {
		Data struct {
			Title        string  `json:"title"`
			StageID      string  `json:"stage_id"`
			StageName    string  `json:"stage_name"`
			FromStageID  *string `json:"from_stage_id"`
			Status       string  `json:"status"`
			AmountCents  int64   `json:"amount_cents"`
			Currency     string  `json:"currency"`
			Conversation *string `json:"conversation_id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(rcv.of("deal.stage_changed")[0].Body), &moved))
	assert.Equal(t, "Plan anual", moved.Data.Title)
	assert.Equal(t, qualified.ID, moved.Data.StageID)
	assert.Equal(t, qualified.Name, moved.Data.StageName)
	require.NotNil(t, moved.Data.FromStageID)
	assert.Equal(t, p.Stages[0].ID, *moved.Data.FromStageID)
	assert.Equal(t, "open", moved.Data.Status)
	assert.Equal(t, int64(50000), moved.Data.AmountCents)
	assert.Equal(t, p.Currency, moved.Data.Currency)
	require.NotNil(t, moved.Data.Conversation)
	assert.Equal(t, conv, *moved.Data.Conversation)

	// To Ganada: tag and note on the conversation, once.
	deal = testkit.Decode[dealOut](t, w.ana.Do(http.MethodPost, "/api/v1/deals/"+deal.ID+"/move",
		fmt.Sprintf(`{"stage_id":%q,"version":%d}`, won.ID, deal.Version)), http.StatusOK)
	w.wait("the rule acted", func() bool { return w.outcomes(rule)["acted"] == 1 })
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_tags WHERE tenant_id = $1 AND conversation_id = $2 AND tag = 'cliente'`, w.tenant, conv))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND conversation_id = $2 AND kind = 'note' AND body = 'Venta cerrada: dar la bienvenida.'`, w.tenant, conv))
	w.wait("deal.won", func() bool { return len(rcv.of("deal.won")) == 1 })

	// Reopened, lost, edited and deleted reach the webhook too.
	deal = testkit.Decode[dealOut](t, w.ana.Do(http.MethodPost, "/api/v1/deals/"+deal.ID+"/move",
		fmt.Sprintf(`{"stage_id":%q,"version":%d}`, qualified.ID, deal.Version)), http.StatusOK)
	deal = testkit.Decode[dealOut](t, w.ana.Do(http.MethodPost, "/api/v1/deals/"+deal.ID+"/move",
		fmt.Sprintf(`{"stage_id":%q,"lost_reason":"Precio","version":%d}`, lost.ID, deal.Version)), http.StatusOK)
	deal = testkit.Decode[dealOut](t, w.ana.Do(http.MethodPut, "/api/v1/deals/"+deal.ID,
		fmt.Sprintf(`{"title":"Plan anual 2027","amount_cents":50000,"version":%d}`, deal.Version)), http.StatusOK)
	require.Equal(t, http.StatusNoContent, w.ana.Do(http.MethodDelete, fmt.Sprintf("/api/v1/deals/%s?version=%d", deal.ID, deal.Version), "").Code)
	w.wait("the other deal events", func() bool {
		return len(rcv.of("deal.reopened")) == 1 && len(rcv.of("deal.lost")) == 1 && len(rcv.of("deal.updated")) == 1 && len(rcv.of("deal.deleted")) == 1
	})

	// A deal without a conversation runs no rule, though its webhooks go.
	contact := testkit.Decode[struct {
		ID string `json:"id"`
	}](t, w.ana.Do(http.MethodPost, "/api/v1/contacts", `{"name":"Sin chat"}`), http.StatusCreated).ID
	solo := testkit.Decode[dealOut](t, w.ana.Do(http.MethodPost, "/api/v1/deals", fmt.Sprintf(`{"title":"Solo","contact_id":%q}`, contact)), http.StatusCreated)
	testkit.Decode[dealOut](t, w.ana.Do(http.MethodPost, "/api/v1/deals/"+solo.ID+"/move",
		fmt.Sprintf(`{"stage_id":%q,"version":%d}`, won.ID, solo.Version)), http.StatusOK)
	w.wait("the second deal.won", func() bool { return len(rcv.of("deal.won")) == 2 })
	// The evaluations of the reopen and lost moves may still be running: wait for all of them.
	w.wait("the evaluations ran", func() bool {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'automations.evaluate' AND args->>'event' = 'deal_stage_changed' AND state <> 'completed'`) == 0
	})
	outcomes := w.outcomes(rule)
	assert.Equal(t, 1, outcomes["acted"])
	assert.Equal(t, 4, w.e.Count(`SELECT count(*) FROM automation_runs WHERE tenant_id = $1 AND rule_id = $2`, w.tenant, rule), "the four moves of the first deal were evaluated, none of the second")
}
