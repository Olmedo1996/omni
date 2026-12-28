//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	webchatdomain "github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type unifyEnv struct {
	*wcWorld
	agent   *testkit.Client
	deliver func(evs ...channels.InboundEvent)
	seq     int
}

type unifyDuplicate struct {
	ID       string `json:"id"`
	Reason   string `json:"reason"`
	Value    string `json:"value"`
	Source   string `json:"source"`
	Contacts []struct {
		ID string `json:"id"`
	} `json:"contacts"`
}

type unifyPage struct {
	Items []unifyDuplicate `json:"items"`
	Total int64            `json:"total"`
}

func newUnifyEnv(t *testing.T) *unifyEnv {
	t.Helper()
	e := testkit.New(t)
	e.WithWorker()
	w := newWebchat(t, e, "Acme", "admin@example.com")
	agent := e.Login(mustUser(e, "agent@example.com", w.tenant, "agent"))
	agent.Activate(w.tenant)
	path := connectSimulator(t, w.admin, "sim-unify")
	srv := httptest.NewServer(e.Handler)
	t.Cleanup(srv.Close)
	send := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	u := &unifyEnv{wcWorld: w, agent: agent}
	u.deliver = func(evs ...channels.InboundEvent) {
		t.Helper()
		_, err := send.Send(context.Background(), evs, simulator.Plan{Duplicates: 1, Parallel: 4})
		require.NoError(t, err)
		waitFor(t, "receipts processed", func() bool {
			return e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'pending'`, w.tenant) == 0
		})
	}
	return u
}

// whatsapp delivers a message from ref whose provider gives phone, as WhatsApp does, and
// returns the contact it landed on.
func (u *unifyEnv) whatsapp(ref, phone string) string {
	u.t.Helper()
	u.seq++
	n := strconv.Itoa(u.seq)
	ev := simulator.Message("ev-"+n, ref, "m-"+n, "hola", time.Now().UTC().Truncate(time.Second))
	ev.ContactPhone = phone
	u.deliver(ev)
	return u.contactOf(ref)
}

func (u *unifyEnv) contactOf(external string) string {
	u.t.Helper()
	var id string
	require.NoError(u.t, u.e.DB.Pool.QueryRow(context.Background(),
		`SELECT contact_id::text FROM contact_identities WHERE external_id = $1`, external).Scan(&id))
	return id
}

// identify signs a site's user with its email and phone, vouching for both when claims is true.
func (u *unifyEnv) identify(user, email, phone string, claims bool) string {
	u.t.Helper()
	v := u.visitor()
	body := `{"identifier":"` + user + `","identifier_hash":"` + sign(u.install.HMACSecret, user) +
		`","email":"` + email + `","phone":"` + phone + `"`
	if claims {
		body += `,"claims_hash":"` + webchatdomain.Sign(u.install.HMACSecret, webchatdomain.ClaimsMessage(user, email, phone)) + `"`
	}
	require.Equal(u.t, http.StatusOK, v.do(http.MethodPost, "/widget/v1/identify", body+"}").Code)
	return u.contactOf(webchatdomain.VerifiedExternalID(user))
}

func (u *unifyEnv) duplicates() unifyPage {
	u.t.Helper()
	return testkit.Decode[unifyPage](u.t, u.admin.Do(http.MethodGet, "/api/v1/contacts/duplicates", ""), http.StatusOK)
}

func (u *unifyEnv) autoMerge(on bool) {
	u.t.Helper()
	st := testkit.Decode[struct {
		Version int `json:"version"`
	}](u.t, u.admin.Do(http.MethodGet, "/api/v1/contacts/settings", ""), http.StatusOK)
	require.Equal(u.t, http.StatusOK, u.admin.Do(http.MethodPut, "/api/v1/contacts/settings",
		`{"auto_merge":`+strconv.FormatBool(on)+`,"version":`+strconv.Itoa(st.Version)+`}`).Code)
}

// Spec 0065: an Argentine mobile written with 15 and the WhatsApp form of the same number are
// one contact; the form refuses the other form; a proved and a written value make a pair
// that waits for a person, who can dismiss it.
func TestContactUnification_PhoneFormsAndPairs(t *testing.T) {
	u := newUnifyEnv(t)
	created := testkit.Decode[struct {
		ID string `json:"id"`
	}](t, u.admin.Do(http.MethodPost, "/api/v1/contacts", `{"name":"Ana","phone":"+54 11 15 2233-4455"}`), http.StatusCreated)

	// WhatsApp writes the number as 549 + area + number: it lands on Ana and proves it.
	require.Equal(t, created.ID, u.whatsapp("5491122334455", "+5491122334455"))
	require.Equal(t, 1, u.e.Count(`SELECT count(*) FROM contacts WHERE id = $1 AND proved_phone = phone AND 'whatsapp' = ANY (proved_by)`, created.ID))

	// The contact form refuses the other form of the same number.
	require.Equal(t, "duplicate_contact", testkit.Code(t,
		u.admin.Do(http.MethodPost, "/api/v1/contacts", `{"name":"Otra","phone":"+5491122334455"}`), http.StatusConflict))

	// A site's user gives the same phone, signed: the phone is skipped and the two are a pair.
	site := u.identify("user-1", "ana@example.com", "+5491122334455", true)
	require.NotEqual(t, created.ID, site)
	p := u.duplicates()
	require.EqualValues(t, 1, p.Total)
	require.Len(t, p.Items, 1)
	d := p.Items[0]
	require.Equal(t, "phone", d.Reason)
	require.Equal(t, "widget", d.Source)
	require.ElementsMatch(t, []string{created.ID, site}, []string{d.Contacts[0].ID, d.Contacts[1].ID})
	// With the setting off (the default) nothing merges on its own.
	time.Sleep(time.Second)
	require.Equal(t, 0, u.e.Count(`SELECT count(*) FROM contacts WHERE merged_into_id IS NOT NULL`))

	of := testkit.Decode[struct {
		Items []unifyDuplicate `json:"items"`
	}](t, u.admin.Do(http.MethodGet, "/api/v1/contacts/"+site+"/duplicates", ""), http.StatusOK)
	require.Len(t, of.Items, 1)

	// Agents cannot see or decide pairs, nor change the setting.
	require.Equal(t, "forbidden", testkit.Code(t, u.agent.Do(http.MethodGet, "/api/v1/contacts/duplicates", ""), http.StatusForbidden))
	require.Equal(t, "forbidden", testkit.Code(t, u.agent.Do(http.MethodPost, "/api/v1/contacts/duplicates/"+d.ID+"/dismiss", ""), http.StatusForbidden))
	require.Equal(t, "forbidden", testkit.Code(t, u.agent.Do(http.MethodPut, "/api/v1/contacts/settings", `{"auto_merge":true,"version":0}`), http.StatusForbidden))

	// Not the same person: the pair is closed for good.
	require.Equal(t, http.StatusNoContent, u.admin.Do(http.MethodPost, "/api/v1/contacts/duplicates/"+d.ID+"/dismiss", "").Code)
	require.Equal(t, "duplicate_closed", testkit.Code(t,
		u.admin.Do(http.MethodPost, "/api/v1/contacts/duplicates/"+d.ID+"/dismiss", ""), http.StatusConflict))
	require.EqualValues(t, 0, u.duplicates().Total)
	require.Equal(t, 1, u.e.Count(`SELECT count(*) FROM audit_events WHERE action = 'contact.duplicate_dismissed'`))

	// A stale version of the settings is refused.
	require.Equal(t, "version_conflict", testkit.Code(t,
		u.admin.Do(http.MethodPut, "/api/v1/contacts/settings", `{"auto_merge":true,"version":7}`), http.StatusConflict))
}

// Spec 0065 §4.4: with the setting on, a phone proved by WhatsApp and the same phone signed
// by the site merge without a person, into the older contact; undoing it dismisses the pair.
func TestContactUnification_AutoMergeAndUndo(t *testing.T) {
	u := newUnifyEnv(t)
	u.autoMerge(true)
	wa := u.whatsapp("5491122334455", "+5491122334455")
	u.e.Exec(`UPDATE conversations SET status = 'resolved', resolved_at = now() WHERE contact_id = $1`, wa)

	// Written, not signed: only a pair.
	written := u.identify("user-0", "", "+5491122334455", false)
	waitFor(t, "pair noted", func() bool { return u.duplicates().Total == 1 })
	time.Sleep(time.Second)
	require.Equal(t, 0, u.e.Count(`SELECT count(*) FROM contacts WHERE id = $1 AND merged_into_id IS NOT NULL`, written))

	site := u.identify("user-1", "ana@example.com", "+5491122334455", true)
	waitFor(t, "merged on its own", func() bool {
		return u.e.Count(`SELECT count(*) FROM contacts WHERE id = $1 AND merged_into_id = $2`, site, wa) == 1
	})
	kept := testkit.Decode[mergeContact](t, u.admin.Do(http.MethodGet, "/api/v1/contacts/"+wa, ""), http.StatusOK)
	require.NotNil(t, kept.Email)
	require.Equal(t, "ana@example.com", *kept.Email, "the kept contact fills what it lacked")
	require.Equal(t, 1, u.e.Count(`SELECT count(*) FROM contacts WHERE id = $1 AND proved_email = email`, wa), "the site's proof moves too")

	type merges struct {
		Items []struct {
			ID        string          `json:"id"`
			Automatic bool            `json:"automatic"`
			Actor     *map[string]any `json:"actor"`
		} `json:"items"`
	}
	ms := testkit.Decode[merges](t, u.admin.Do(http.MethodGet, "/api/v1/contacts/"+wa+"/merges", ""), http.StatusOK)
	require.Len(t, ms.Items, 1)
	require.True(t, ms.Items[0].Automatic)
	require.Nil(t, ms.Items[0].Actor)
	require.Equal(t, 1, u.e.Count(`SELECT count(*) FROM contact_duplicates WHERE state = 'merged'`))

	// Undo says they are not the same person: the pair is dismissed and not merged again.
	require.Equal(t, http.StatusOK, u.admin.Do(http.MethodPost, "/api/v1/contacts/"+wa+"/merges/"+ms.Items[0].ID+"/undo", "").Code)
	require.Equal(t, 1, u.e.Count(`SELECT count(*) FROM contact_duplicates WHERE state = 'dismissed' AND (contact_low = $1 OR contact_high = $1)`, site))
	require.Equal(t, 0, u.e.Count(`SELECT count(*) FROM contacts WHERE id = $1 AND merged_into_id IS NOT NULL`, site))
}

// Spec 0065: two contacts proving the same phone at once make one pair, not two, and a
// single merge.
func TestContactUnification_ParallelProofs(t *testing.T) {
	u := newUnifyEnv(t)
	u.autoMerge(true)
	wa := u.whatsapp("5491122334455", "+5491122334455")
	u.e.Exec(`UPDATE conversations SET status = 'resolved', resolved_at = now() WHERE contact_id = $1`, wa)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v := u.visitor()
			body := `{"identifier":"user-1","identifier_hash":"` + sign(u.install.HMACSecret, "user-1") +
				`","phone":"+5491122334455","claims_hash":"` + webchatdomain.Sign(u.install.HMACSecret, webchatdomain.ClaimsMessage("user-1", "", "+5491122334455")) + `"}`
			v.do(http.MethodPost, "/widget/v1/identify", body)
		}()
	}
	wg.Wait()
	waitFor(t, "one merge", func() bool {
		return u.e.Count(`SELECT count(*) FROM contact_merges WHERE automatic`) == 1
	})
	require.Equal(t, 1, u.e.Count(`SELECT count(*) FROM contact_duplicates`))
}

// Spec 0065: after the merge the contact has a conversation on each channel; the list counts
// them by channel and filters by one.
func TestContactUnification_ChannelsOfAContact(t *testing.T) {
	u := newUnifyEnv(t)
	u.autoMerge(true)
	wa := u.whatsapp("5491122334455", "+5491122334455")
	u.e.Exec(`UPDATE conversations SET status = 'resolved', resolved_at = now() WHERE contact_id = $1`, wa)

	v := u.visitor()
	user := "user-9"
	require.Equal(t, http.StatusOK, v.do(http.MethodPost, "/widget/v1/identify", `{"identifier":"`+user+`","identifier_hash":"`+
		sign(u.install.HMACSecret, user)+`","phone":"+5491122334455","claims_hash":"`+
		webchatdomain.Sign(u.install.HMACSecret, webchatdomain.ClaimsMessage(user, "", "+5491122334455"))+`"}`).Code)
	waitFor(t, "merged on its own", func() bool {
		return u.e.Count(`SELECT count(*) FROM contact_merges WHERE kept_id = $1 AND automatic`, wa) == 1
	})
	v.send(uuid.New(), "hola desde la web")

	type channels struct {
		Items []struct {
			Channel string `json:"channel"`
			Count   int64  `json:"count"`
		} `json:"items"`
	}
	got := testkit.Decode[channels](t, u.admin.Do(http.MethodGet, "/api/v1/conversations/channels?contact_id="+wa, ""), http.StatusOK)
	byChannel := map[string]int64{}
	for _, c := range got.Items {
		byChannel[c.Channel] = c.Count
	}
	require.Equal(t, map[string]int64{"simulator": 1, "webchat": 1}, byChannel)

	type page struct {
		Items []struct {
			InboxID string `json:"inbox_id"`
		} `json:"items"`
	}
	web := testkit.Decode[page](t, u.admin.Do(http.MethodGet, "/api/v1/conversations?contact_id="+wa+"&channel=webchat", ""), http.StatusOK)
	require.Len(t, web.Items, 1)
	require.Equal(t, u.inbox, web.Items[0].InboxID)
	all := testkit.Decode[page](t, u.admin.Do(http.MethodGet, "/api/v1/conversations?contact_id="+wa, ""), http.StatusOK)
	require.Len(t, all.Items, 2)

	// An agent of no inbox sees no conversation of the contact.
	none := testkit.Decode[channels](t, u.agent.Do(http.MethodGet, "/api/v1/conversations/channels?contact_id="+wa, ""), http.StatusOK)
	require.Empty(t, none.Items)
}
