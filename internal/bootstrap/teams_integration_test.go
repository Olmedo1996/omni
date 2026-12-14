//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type teamBody struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MemberCount int    `json:"member_count"`
	IsMember    bool   `json:"is_member"`
}

type teamConv struct {
	ID       string  `json:"id"`
	Assignee *string `json:"assignee_id"`
	TeamID   *string `json:"team_id"`
	Version  int     `json:"version"`
}

type teamConvList struct {
	Items []teamConv `json:"items"`
}

// Spec 0019 end to end: administrators manage teams, conversations are handed to a team by
// whom the rules allow, an owner outside the team goes back to its queue, the filters see
// the team, concurrent hand-overs need the version, and nothing crosses companies.
func TestTeams_HandOverEndToEnd(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenant, other := e.Company("Acme", nil), e.Company("Beta", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	ana := e.Login(mustUser(e, "ana@example.com", tenant, "agent"))
	ben := e.Login(mustUser(e, "ben@example.com", tenant, "agent"))
	cris := e.Login(mustUser(e, "cris@example.com", tenant, "agent")) // in the inbox, never owns it
	outsider := e.Login(mustUser(e, "out@example.com", other, "admin"))
	for _, c := range []*testkit.Client{admin, ana, ben, cris} {
		c.Activate(tenant)
	}
	outsider.Activate(other)

	// Only administrators manage teams; everybody reads them.
	require.Equal(t, http.StatusForbidden, ana.Do(http.MethodPost, "/api/v1/teams", `{"name":"Billing"}`).Code)
	billing := testkit.Decode[teamBody](t, admin.Do(http.MethodPost, "/api/v1/teams", `{"name":"Billing"}`), http.StatusCreated)
	support := testkit.Decode[teamBody](t, admin.Do(http.MethodPost, "/api/v1/teams", `{"name":"Support"}`), http.StatusCreated)
	require.Equal(t, "team_name_taken", testkit.Code(t, admin.Do(http.MethodPost, "/api/v1/teams", `{"name":"billing"}`), http.StatusConflict))
	require.Equal(t, "validation_failed", testkit.Code(t, admin.Do(http.MethodPost, "/api/v1/teams", `{"name":"   "}`), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/teams/"+billing.ID+"/members", `{"user_ids":["`+ben.UserID.String()+`"]}`).Code)
	require.Equal(t, "invalid_member", testkit.Code(t, admin.Do(http.MethodPost, "/api/v1/teams/"+billing.ID+"/members",
		`{"user_ids":["`+outsider.UserID.String()+`"]}`), http.StatusUnprocessableEntity))
	mine := testkit.Decode[struct{ Items []teamBody }](t, ben.Do(http.MethodGet, "/api/v1/teams", ""), http.StatusOK).Items
	require.Len(t, mine, 2)
	require.True(t, mine[0].IsMember, "ben is in Billing")
	require.Empty(t, testkit.Decode[struct{ Items []teamBody }](t, outsider.Do(http.MethodGet, "/api/v1/teams", ""), http.StatusOK).Items)
	require.Equal(t, http.StatusNotFound, outsider.Do(http.MethodGet, "/api/v1/teams/"+billing.ID, "").Code)

	// A conversation in an inbox where ana, ben and cris are members.
	path := connectSimulator(t, admin, "sim-teams")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	_, err := sender.Send(context.Background(), []channels.InboundEvent{simulator.Message("ev-1", "ana", "pm-1", "hola", time.Now().UTC())}, simulator.Plan{})
	require.NoError(t, err)
	waitFor(t, "conversation", func() bool { return e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, tenant) == 1 })
	conv := testkit.Decode[convList](t, admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK).Items[0]
	url := "/api/v1/conversations/" + conv.ID
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/inboxes/"+conv.InboxID+"/members",
		`{"user_ids":["`+ana.UserID.String()+`","`+ben.UserID.String()+`","`+cris.UserID.String()+`"]}`).Code)
	get := func() teamConv { return testkit.Decode[teamConv](t, admin.Do(http.MethodGet, url, ""), http.StatusOK) }
	// setTeam sends with a copy of the client, so concurrent calls never share its headers.
	setTeam := func(c *testkit.Client, team string, version int) *httptest.ResponseRecorder {
		withVersion := *c
		withVersion.Extra = map[string]string{"If-Match": `"` + itoa(version) + `"`}
		body := `{"team_id":null}`
		if team != "" {
			body = `{"team_id":"` + team + `"}`
		}
		return withVersion.Do(http.MethodPut, url+"/team", body)
	}
	events := func(kind string) int {
		return e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = $2`, conv.ID, kind)
	}

	// ana owns it. cris, a colleague who does not own it, may not hand it over; ana may.
	require.Equal(t, http.StatusOK, ana.Do(http.MethodPost, url+"/claim", "").Code)
	c := get()
	require.Equal(t, "forbidden", testkit.Code(t, setTeam(cris, billing.ID, c.Version), http.StatusForbidden))
	require.Equal(t, http.StatusPreconditionRequired, ana.Do(http.MethodPut, url+"/team", `{"team_id":"`+billing.ID+`"}`).Code)
	require.Equal(t, "unknown_team", testkit.Code(t, setTeam(ana, id.New().String(), c.Version), http.StatusUnprocessableEntity))
	outsiderTeam := testkit.Decode[teamBody](t, outsider.Do(http.MethodPost, "/api/v1/teams", `{"name":"Billing"}`), http.StatusCreated)
	require.Equal(t, "unknown_team", testkit.Code(t, setTeam(ana, outsiderTeam.ID, c.Version), http.StatusUnprocessableEntity),
		"a team of another company does not exist here")

	// ana is not in Billing, so the conversation goes to Billing's queue.
	handed := testkit.Decode[teamConv](t, setTeam(ana, billing.ID, c.Version), http.StatusOK)
	require.Equal(t, billing.ID, *handed.TeamID)
	require.Nil(t, handed.Assignee, "the owner is not in the team")
	require.Equal(t, 1, events("team_changed"))
	require.Equal(t, 1, events("unassigned"))
	same := testkit.Decode[teamConv](t, setTeam(admin, billing.ID, handed.Version), http.StatusOK)
	require.Equal(t, handed.Version, same.Version, "the same team again changes nothing")
	require.Equal(t, 1, events("team_changed"))

	// Filters: the team's queue, my teams and no team.
	list := func(c *testkit.Client, q string) []teamConv {
		return testkit.Decode[teamConvList](t, c.Do(http.MethodGet, "/api/v1/conversations?"+q, ""), http.StatusOK).Items
	}
	require.Len(t, list(ben, "team_id="+billing.ID+"&assignee=unassigned"), 1)
	require.Len(t, list(ben, "team=mine"), 1)
	require.Empty(t, list(ana, "team=mine"), "ana is in no team")
	require.Empty(t, list(admin, "team=none"))
	require.Empty(t, list(admin, "team_id="+support.ID))
	require.Empty(t, list(outsider, "team_id="+billing.ID))

	// ben is in Billing: he takes it and keeps it when an administrator confirms the team.
	require.Equal(t, http.StatusOK, ben.Do(http.MethodPost, url+"/claim", "").Code)
	c = get()
	require.Equal(t, ben.UserID.String(), *c.Assignee)

	// Twenty hand-overs with the same version: one wins, one more event.
	var wg sync.WaitGroup
	codes := make(chan int, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- setTeam(admin, support.ID, c.Version).Code
		}()
	}
	wg.Wait()
	close(codes)
	wins, conflicts := 0, 0
	for code := range codes {
		switch code {
		case http.StatusOK:
			wins++
		case http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("unexpected status %d", code)
		}
	}
	require.Equal(t, 1, wins)
	require.Equal(t, 19, conflicts)
	require.Equal(t, 2, events("team_changed"))
	c = get()
	require.Equal(t, support.ID, *c.TeamID)
	require.Nil(t, c.Assignee, "ben is not in Support")

	// Taking the team away keeps the owner; deleting a team keeps the conversation and its owner.
	require.Equal(t, http.StatusOK, ben.Do(http.MethodPost, url+"/claim", "").Code)
	c = get()
	none := testkit.Decode[teamConv](t, setTeam(ben, "", c.Version), http.StatusOK)
	require.Nil(t, none.TeamID)
	require.Equal(t, ben.UserID.String(), *none.Assignee)
	back := testkit.Decode[teamConv](t, setTeam(admin, billing.ID, none.Version), http.StatusOK)
	require.Equal(t, ben.UserID.String(), *back.Assignee, "ben is in Billing")
	require.Equal(t, http.StatusNoContent, admin.Do(http.MethodDelete, "/api/v1/teams/"+billing.ID, "").Code)
	c = get()
	require.Nil(t, c.TeamID)
	require.Equal(t, ben.UserID.String(), *c.Assignee)
	require.Len(t, list(admin, "team=none"), 1)
}
