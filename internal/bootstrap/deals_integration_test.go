//go:build integration

package bootstrap_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type stageOut struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Probability int    `json:"probability"`
}

type pipelineOut struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Currency string     `json:"currency"`
	Version  int        `json:"version"`
	Stages   []stageOut `json:"stages"`
}

type dealOut struct {
	ID          string  `json:"id"`
	StageID     string  `json:"stage_id"`
	Title       string  `json:"title"`
	ContactName string  `json:"contact_name"`
	OwnerName   string  `json:"owner_name"`
	Status      string  `json:"status"`
	LostReason  *string `json:"lost_reason"`
	Version     int     `json:"version"`
}

type boardOut struct {
	Columns []struct {
		Stage    stageOut  `json:"stage"`
		Count    int       `json:"count"`
		Amount   int64     `json:"amount_cents"`
		Weighted int64     `json:"weighted_cents"`
		Deals    []dealOut `json:"deals"`
	} `json:"columns"`
}

// Spec 0060 §12 through the whole stack: the first visit creates «Ventas» once, deals are
// created, moved, ordered, won, lost with a reason and reopened, the board counts them, a
// stage with deals cannot be archived, and the history and the contact's list follow.
func TestDeals_PipelineBoardAndMoves(t *testing.T) {
	e := testkit.New(t)
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	admin.Activate(tenant)
	agent := e.Login(mustUser(e, "agent@example.com", tenant, "agent"))
	agent.Activate(tenant)

	// Two first visits at once create one pipeline.
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			agent.Do(http.MethodGet, "/api/v1/pipelines", "")
		}()
	}
	wg.Wait()
	list := testkit.Decode[struct {
		Items []pipelineOut `json:"items"`
	}](t, agent.Do(http.MethodGet, "/api/v1/pipelines", ""), http.StatusOK)
	require.Len(t, list.Items, 1)
	p := list.Items[0]
	assert.Equal(t, "Ventas", p.Name)
	require.Len(t, p.Stages, 6)
	assert.Equal(t, []string{"open", "open", "open", "open", "won", "lost"},
		[]string{p.Stages[0].Kind, p.Stages[1].Kind, p.Stages[2].Kind, p.Stages[3].Kind, p.Stages[4].Kind, p.Stages[5].Kind})
	proposal, won, lost := p.Stages[2], p.Stages[4], p.Stages[5]
	assert.Equal(t, 50, proposal.Probability)

	// Only admins change pipelines.
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodPost, "/api/v1/pipelines", `{"name":"Renovaciones","currency":"USD"}`).Code)

	contact := testkit.Decode[struct {
		ID string `json:"id"`
	}](t, agent.Do(http.MethodPost, "/api/v1/contacts", `{"name":"Ana Pérez"}`), http.StatusCreated).ID
	mk := func(title string, amount int) dealOut {
		return testkit.Decode[dealOut](t, agent.Do(http.MethodPost, "/api/v1/deals",
			fmt.Sprintf(`{"title":%q,"contact_id":%q,"amount_cents":%d,"stage_id":%q}`, title, contact, amount, proposal.ID)), http.StatusCreated)
	}
	a, b, c := mk("Plan anual", 10000), mk("Licencias", 20000), mk("Soporte", 30000)
	assert.Equal(t, "Ana Pérez", a.ContactName)
	assert.Equal(t, "agent", a.OwnerName[:5], "the creator owns it")
	assert.Equal(t, http.StatusUnprocessableEntity, agent.Do(http.MethodPost, "/api/v1/deals", `{"title":"x"}`).Code)

	board := testkit.Decode[boardOut](t, agent.Do(http.MethodGet, "/api/v1/pipelines/"+p.ID+"/board", ""), http.StatusOK)
	col := board.Columns[2]
	assert.Equal(t, 3, col.Count)
	assert.Equal(t, int64(60000), col.Amount)
	assert.Equal(t, int64(30000), col.Weighted)
	assert.Equal(t, []string{a.ID, b.ID, c.ID}, []string{col.Deals[0].ID, col.Deals[1].ID, col.Deals[2].ID})

	// Reorder: c between a and b.
	c = testkit.Decode[dealOut](t, agent.Do(http.MethodPost, "/api/v1/deals/"+c.ID+"/move",
		fmt.Sprintf(`{"stage_id":%q,"before_id":%q,"after_id":%q,"version":%d}`, proposal.ID, a.ID, b.ID, c.Version)), http.StatusOK)
	board = testkit.Decode[boardOut](t, agent.Do(http.MethodGet, "/api/v1/pipelines/"+p.ID+"/board", ""), http.StatusOK)
	col = board.Columns[2]
	assert.Equal(t, []string{a.ID, c.ID, b.ID}, []string{col.Deals[0].ID, col.Deals[1].ID, col.Deals[2].ID})

	// A stale version is refused.
	assert.Equal(t, "version_conflict", testkit.Code(t, agent.Do(http.MethodPost, "/api/v1/deals/"+c.ID+"/move",
		fmt.Sprintf(`{"stage_id":%q,"version":1}`, won.ID)), http.StatusConflict))

	// Won; lost needs a reason; reopened.
	c = testkit.Decode[dealOut](t, agent.Do(http.MethodPost, "/api/v1/deals/"+c.ID+"/move",
		fmt.Sprintf(`{"stage_id":%q,"version":%d}`, won.ID, c.Version)), http.StatusOK)
	assert.Equal(t, "won", c.Status)
	assert.Equal(t, http.StatusUnprocessableEntity, agent.Do(http.MethodPost, "/api/v1/deals/"+b.ID+"/move",
		fmt.Sprintf(`{"stage_id":%q,"version":%d}`, lost.ID, b.Version)).Code)
	b = testkit.Decode[dealOut](t, agent.Do(http.MethodPost, "/api/v1/deals/"+b.ID+"/move",
		fmt.Sprintf(`{"stage_id":%q,"lost_reason":"Precio","version":%d}`, lost.ID, b.Version)), http.StatusOK)
	assert.Equal(t, "lost", b.Status)
	require.NotNil(t, b.LostReason)
	b = testkit.Decode[dealOut](t, agent.Do(http.MethodPost, "/api/v1/deals/"+b.ID+"/move",
		fmt.Sprintf(`{"stage_id":%q,"version":%d}`, p.Stages[0].ID, b.Version)), http.StatusOK)
	assert.Equal(t, "open", b.Status)
	assert.Nil(t, b.LostReason)

	board = testkit.Decode[boardOut](t, agent.Do(http.MethodGet, "/api/v1/pipelines/"+p.ID+"/board", ""), http.StatusOK)
	assert.Equal(t, 1, board.Columns[2].Count)
	assert.Equal(t, 1, board.Columns[4].Count, "won this month")
	assert.Equal(t, int64(30000), board.Columns[4].Weighted)

	events := testkit.Decode[struct {
		Items []struct {
			Kind string `json:"kind"`
		} `json:"items"`
	}](t, agent.Do(http.MethodGet, "/api/v1/deals/"+b.ID+"/events", ""), http.StatusOK)
	kinds := make([]string, 0, len(events.Items))
	for _, ev := range events.Items {
		kinds = append(kinds, ev.Kind)
	}
	assert.Equal(t, []string{"created", "lost", "reopened"}, kinds)

	mine := testkit.Decode[boardOut](t, admin.Do(http.MethodGet, "/api/v1/pipelines/"+p.ID+"/board?mine=true", ""), http.StatusOK)
	assert.Zero(t, mine.Columns[2].Count, "the admin owns none")
	search := testkit.Decode[boardOut](t, agent.Do(http.MethodGet, "/api/v1/pipelines/"+p.ID+"/board?q=anual", ""), http.StatusOK)
	assert.Equal(t, 1, search.Columns[2].Count)

	contactDeals := testkit.Decode[struct {
		Items []dealOut `json:"items"`
	}](t, agent.Do(http.MethodGet, "/api/v1/contacts/"+contact+"/deals", ""), http.StatusOK)
	assert.Len(t, contactDeals.Items, 3)

	// A stage with deals is not archived; renaming and reordering keeps the others.
	stages := `[`
	for i, st := range p.Stages {
		if i == 0 {
			continue // left out: archived, but it holds b
		}
		if i > 1 {
			stages += ","
		}
		stages += fmt.Sprintf(`{"id":%q,"name":%q,"kind":%q,"probability":%d}`, st.ID, st.Name, st.Kind, st.Probability)
	}
	stages += `]`
	assert.Equal(t, "stage_not_empty", testkit.Code(t, admin.Do(http.MethodPut, "/api/v1/pipelines/"+p.ID+"/stages",
		fmt.Sprintf(`{"version":%d,"stages":%s}`, p.Version, stages)), http.StatusConflict))
	renamed := testkit.Decode[pipelineOut](t, admin.Do(http.MethodPut, "/api/v1/pipelines/"+p.ID+"/stages",
		fmt.Sprintf(`{"version":%d,"stages":[{"id":%q,"name":"Contacto","kind":"open","probability":5},{"name":"Demo","kind":"open","probability":30},
		{"id":%q,"name":"Propuesta","kind":"open","probability":50},{"id":%q,"name":"Ganada","kind":"won"},{"id":%q,"name":"Perdida","kind":"lost"}]}`,
			p.Version, p.Stages[0].ID, proposal.ID, won.ID, lost.ID)), http.StatusOK)
	require.Len(t, renamed.Stages, 5)
	assert.Equal(t, "Demo", renamed.Stages[1].Name)
	assert.Greater(t, renamed.Version, p.Version)
	assert.Equal(t, http.StatusUnprocessableEntity, admin.Do(http.MethodPut, "/api/v1/pipelines/"+p.ID+"/stages",
		fmt.Sprintf(`{"version":%d,"stages":[{"name":"Solo","kind":"open"},{"name":"Perdida","kind":"lost"}]}`, renamed.Version)).Code)

	// Delete at the version read.
	require.Equal(t, http.StatusNoContent, agent.Do(http.MethodDelete, fmt.Sprintf("/api/v1/deals/%s?version=%d", a.ID, a.Version), "").Code)
	require.Equal(t, http.StatusNotFound, agent.Do(http.MethodGet, "/api/v1/deals/"+a.ID, "").Code)
	assert.Equal(t, 1, e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'deal.won'`, tenant))
}

// Two cards dropped at the end of the same column at once end up at different places.
func TestDeals_ConcurrentMovesKeepOrder(t *testing.T) {
	e := testkit.New(t)
	tenant := e.Company("Acme", nil)
	agent := e.Login(mustUser(e, "agent@example.com", tenant, "agent"))
	agent.Activate(tenant)
	p := testkit.Decode[struct {
		Items []pipelineOut `json:"items"`
	}](t, agent.Do(http.MethodGet, "/api/v1/pipelines", ""), http.StatusOK).Items[0]
	contact := testkit.Decode[struct {
		ID string `json:"id"`
	}](t, agent.Do(http.MethodPost, "/api/v1/contacts", `{"name":"Beto"}`), http.StatusCreated).ID
	var ds []dealOut
	for i := range 6 {
		ds = append(ds, testkit.Decode[dealOut](t, agent.Do(http.MethodPost, "/api/v1/deals",
			fmt.Sprintf(`{"title":"D%d","contact_id":%q}`, i, contact)), http.StatusCreated))
	}
	target := p.Stages[1].ID
	var wg sync.WaitGroup
	for _, d := range ds {
		wg.Add(1)
		go func() {
			defer wg.Done()
			agent.Do(http.MethodPost, "/api/v1/deals/"+d.ID+"/move", fmt.Sprintf(`{"stage_id":%q,"version":%d}`, target, d.Version))
		}()
	}
	wg.Wait()
	assert.Equal(t, 6, e.Count(`SELECT count(DISTINCT position) FROM deals WHERE tenant_id = $1 AND stage_id = $2`, tenant, target))
}
