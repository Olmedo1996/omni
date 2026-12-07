//go:build integration

package tenancy_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// race runs the n requests at the same time (a barrier releases them together) and
// returns their status codes. No require inside the goroutines.
func race(n int, do func(i int) int) []int {
	start := make(chan struct{})
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			codes[i] = do(i)
		})
	}
	close(start)
	wg.Wait()
	return codes
}

func tally(codes []int) map[int]int {
	out := map[int]int{}
	for _, c := range codes {
		out[c]++
	}
	return out
}

// adminPair is two admins, ana and sam, logged in once; each round gets a new company
// where both are its only admins, active in both sessions.
type adminPair struct {
	e        *env
	ana, sam *client
}

func newAdminPair(t *testing.T) adminPair {
	e := newEnv(t)
	e.user("ana@example.com")
	e.user("sam@example.com")
	return adminPair{e: e, ana: e.login("ana@example.com"), sam: e.login("sam@example.com")}
}

func (p adminPair) round() uuid.UUID {
	tid := p.e.company("Acme", map[uuid.UUID]string{p.ana.userID: "admin", p.sam.userID: "admin"})
	p.ana.activate(tid)
	p.sam.activate(tid)
	return tid
}

func (p adminPair) admins(tid uuid.UUID) int {
	return p.e.count(`SELECT count(*) FROM memberships WHERE tenant_id = $1 AND role = 'admin'`, tid)
}

const rounds = 40

// Spec 0004 §6: two admins demote each other at the same time → one admin is left.
func TestConcurrent_TwoDemotionsLeaveOneAdmin(t *testing.T) {
	p := newAdminPair(t)
	for range rounds {
		tid := p.round()
		codes := race(2, func(i int) int {
			if i == 0 {
				return p.ana.do(http.MethodPatch, "/api/v1/tenant/members/"+p.sam.userID.String(), `{"role":"agent"}`).Code
			}
			return p.sam.do(http.MethodPatch, "/api/v1/tenant/members/"+p.ana.userID.String(), `{"role":"agent"}`).Code
		})
		require.Equal(t, 1, p.admins(tid), "%v", codes)
		// The loser gets 409 last_admin, or 403 if it was demoted before acting.
		require.Equal(t, 1, tally(codes)[http.StatusOK], "%v", codes)
	}
}

// One admin leaves while the other demotes them → one admin is left.
func TestConcurrent_DemoteAndLeaveLeaveOneAdmin(t *testing.T) {
	p := newAdminPair(t)
	for range rounds {
		tid := p.round()
		codes := race(2, func(i int) int {
			if i == 0 {
				return p.ana.do(http.MethodPost, "/api/v1/tenant/leave", "").Code
			}
			return p.sam.do(http.MethodPatch, "/api/v1/tenant/members/"+p.ana.userID.String(), `{"role":"agent"}`).Code
		})
		require.Equal(t, 1, p.admins(tid), "%v", codes)
	}
}

// Ten invitations to the same email at once → one open invitation and one job.
func TestConcurrent_TenInvitationsSameEmail(t *testing.T) {
	tm := newTeam(t)
	codes := race(10, func(int) int {
		return tm.admin.do(http.MethodPost, "/api/v1/tenant/invitations", `{"email":"zoe@example.com","role":"agent"}`).Code
	})
	require.Equal(t, map[int]int{http.StatusCreated: 1, http.StatusConflict: 9}, tally(codes))
	require.Equal(t, 1, tm.e.count(`SELECT count(*) FROM invitations WHERE tenant_id = $1`, tm.id))
	require.Equal(t, 1, tm.e.count(`SELECT count(*) FROM river_job WHERE kind = 'tenancy.send_invitation'`))
}

// Ten accepts of the same link (double click, tabs) → one membership.
func TestConcurrent_TenAcceptsSameToken(t *testing.T) {
	tm := newTeam(t)
	zid := tm.e.user("zoe@example.com")
	zoe := tm.e.login("zoe@example.com")
	tok := tm.linkToken(tm.invite("zoe@example.com", "agent").ID)

	codes := race(10, func(int) int {
		return zoe.do(http.MethodPost, "/api/v1/invitations/accept", tokenBody(tok)).Code
	})
	require.Equal(t, map[int]int{http.StatusOK: 1, http.StatusBadRequest: 9}, tally(codes))
	require.Equal(t, 1, tm.e.count(`SELECT count(*) FROM memberships WHERE user_id = $1`, zid))
}

// Ten accept-new of the same link → one user and one membership.
func TestConcurrent_TenAcceptNewSameToken(t *testing.T) {
	tm := newTeam(t)
	tok := tm.linkToken(tm.invite("zoe@example.com", "agent").ID)

	codes := race(10, func(i int) int {
		return tm.e.anon().do(http.MethodPost, "/api/v1/invitations/accept-new", acceptNewBody(tok, fmt.Sprintf("Zoe %d", i))).Code
	})
	require.Equal(t, 1, tally(codes)[http.StatusNoContent], "%v", codes)
	require.Equal(t, 1, tm.e.count(`SELECT count(*) FROM users WHERE email = 'zoe@example.com'`))
	require.Equal(t, 1, tm.e.count(`SELECT count(*) FROM memberships m JOIN users u ON u.id = m.user_id WHERE u.email = 'zoe@example.com'`))
}

// Accepting while an admin revokes: one of them wins, never both.
func TestConcurrent_AcceptWhileRevoking(t *testing.T) {
	tm := newTeam(t)
	tm.e.user("zoe@example.com")
	zoe := tm.e.login("zoe@example.com")
	for i := range 5 {
		inv := tm.invite(fmt.Sprintf("zoe+%d@example.com", i), "agent")
		tm.e.exec(`UPDATE invitations SET email = 'zoe@example.com' WHERE id = $1`, inv.ID)
		tok := tm.linkToken(inv.ID)
		race(2, func(i int) int {
			if i == 0 {
				return zoe.do(http.MethodPost, "/api/v1/invitations/accept", tokenBody(tok)).Code
			}
			return tm.admin.do(http.MethodDelete, "/api/v1/tenant/invitations/"+inv.ID.String(), "").Code
		})
		require.Equal(t, 1, tm.e.count(`SELECT count(*) FROM invitations WHERE id = $1 AND (accepted_at IS NULL) <> (revoked_at IS NULL)`, inv.ID))
		tm.e.exec(`DELETE FROM memberships WHERE tenant_id = $1 AND user_id = $2`, tm.id, zoe.userID)
	}
}

// Five /setup at the same time (different emails) → one company, one admin.
func TestConcurrent_FiveSetups(t *testing.T) {
	e := newEnv(t)
	sc := e.setupCode()
	codes := race(5, func(i int) int {
		return e.anon().do(http.MethodPost, "/api/v1/setup", setupBody(sc, fmt.Sprintf("admin%d@example.com", i), password)).Code
	})
	require.Equal(t, map[int]int{http.StatusCreated: 1, http.StatusConflict: 4}, tally(codes))
	require.Equal(t, 1, e.count(`SELECT count(*) FROM tenants`))
	require.Equal(t, 1, e.count(`SELECT count(*) FROM users`))
	require.Equal(t, 1, e.count(`SELECT count(*) FROM memberships WHERE role = 'admin'`))
}
