//go:build integration

package bootstrap_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type reportOut struct {
	Created   int64 `json:"created"`
	Won       int64 `json:"won"`
	WonAmount int64 `json:"won_amount_cents"`
	Lost      int64 `json:"lost"`
	WinRate   *int  `json:"win_rate"`
	Stages    []struct {
		Name       string `json:"name"`
		Reached    int64  `json:"reached"`
		OpenCount  int64  `json:"open_count"`
		OpenAmount int64  `json:"open_amount_cents"`
	} `json:"stages"`
	LostReasons []struct {
		Reason string `json:"reason"`
		Count  int64  `json:"count"`
	} `json:"lost_reasons"`
	Owners []struct {
		OwnerID   *string `json:"owner_id"`
		Won       int64   `json:"won"`
		WonAmount int64   `json:"won_amount_cents"`
		Open      int64   `json:"open"`
	} `json:"owners"`
}

// Spec 0073: the report of a pipeline counts how far the deals of the period got (a deal moved
// back still reached the stage it was in, a won one reached them all), what was won and lost,
// why, and what each owner won and has open; a deal created before the period counts only if it
// closed in it.
func TestDeals_PipelineReport(t *testing.T) {
	e := testkit.New(t)
	tenant := e.Company("Acme", nil)
	agent := e.Login(mustUser(e, "agent@example.com", tenant, "agent"))
	agent.Activate(tenant)
	p := testkit.Decode[struct {
		Items []pipelineOut `json:"items"`
	}](t, agent.Do(http.MethodGet, "/api/v1/pipelines", ""), http.StatusOK).Items[0]
	first, second, third, won, lost := p.Stages[0], p.Stages[1], p.Stages[2], p.Stages[4], p.Stages[5]
	contact := testkit.Decode[struct {
		ID string `json:"id"`
	}](t, agent.Do(http.MethodPost, "/api/v1/contacts", `{"name":"Ana Pérez"}`), http.StatusCreated).ID
	mk := func(title string, amount int, stage string) dealOut {
		return testkit.Decode[dealOut](t, agent.Do(http.MethodPost, "/api/v1/deals",
			fmt.Sprintf(`{"title":%q,"contact_id":%q,"amount_cents":%d,"stage_id":%q}`, title, contact, amount, stage)), http.StatusCreated)
	}
	move := func(d dealOut, stage, extra string) dealOut {
		return testkit.Decode[dealOut](t, agent.Do(http.MethodPost, "/api/v1/deals/"+d.ID+"/move",
			fmt.Sprintf(`{"stage_id":%q,"version":%d%s}`, stage, d.Version, extra)), http.StatusOK)
	}
	a := mk("Plan anual", 10000, first.ID)
	move(a, won.ID, "")
	b := mk("Licencias", 20000, first.ID)
	b = move(b, third.ID, "")
	move(b, first.ID, "") // moved back: it still reached the third stage
	c := mk("Soporte", 30000, second.ID)
	move(c, lost.ID, `,"lost_reason":"Precio"`)
	mk("Consultoría", 5000, first.ID)
	// Created long ago and won now: counts as won, not as created.
	old := mk("Renovación", 7000, first.ID)
	e.Exec(`UPDATE deals SET created_at = now() - interval '100 days' WHERE id = $1`, old.ID)
	move(old, won.ID, "")

	r := testkit.Decode[reportOut](t, agent.Do(http.MethodGet, "/api/v1/pipelines/"+p.ID+"/report?days=30", ""), http.StatusOK)
	assert.Equal(t, int64(4), r.Created)
	assert.Equal(t, int64(2), r.Won)
	assert.Equal(t, int64(17000), r.WonAmount)
	assert.Equal(t, int64(1), r.Lost)
	require.NotNil(t, r.WinRate)
	assert.Equal(t, 67, *r.WinRate)
	require.Len(t, r.Stages, 4)
	assert.Equal(t, []int64{4, 3, 2, 1}, []int64{r.Stages[0].Reached, r.Stages[1].Reached, r.Stages[2].Reached, r.Stages[3].Reached},
		"all four reached the first; b, c and the won one the second; b and the won one the third")
	assert.Equal(t, int64(2), r.Stages[0].OpenCount)
	assert.Equal(t, int64(25000), r.Stages[0].OpenAmount)
	require.Len(t, r.LostReasons, 1)
	assert.Equal(t, "Precio", r.LostReasons[0].Reason)
	require.Len(t, r.Owners, 1)
	assert.Equal(t, agent.UserID.String(), *r.Owners[0].OwnerID)
	assert.Equal(t, int64(2), r.Owners[0].Won)
	assert.Equal(t, int64(2), r.Owners[0].Open)

	// Seven days ago the old deal was already created but not won: a year counts it as created.
	r = testkit.Decode[reportOut](t, agent.Do(http.MethodGet, "/api/v1/pipelines/"+p.ID+"/report?days=365", ""), http.StatusOK)
	assert.Equal(t, int64(5), r.Created)
	assert.Equal(t, http.StatusUnprocessableEntity, agent.Do(http.MethodGet, "/api/v1/pipelines/"+p.ID+"/report?days=12", "").Code)
}
