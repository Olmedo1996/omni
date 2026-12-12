//go:build integration

package contacts_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
)

// Correctness under concurrency is PostgreSQL's job (unique indexes, ON CONFLICT, row
// locks): these tests start many callers at once and check what is left in the tables.

const racers = 20

func TestResolveRace_SameNewIdentityMakesOneContact(t *testing.T) {
	w := newResolveWorld(t)
	in := contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "34600123456", MatchPhone: "+34600123456", ProfileName: "Ana"}
	ids := make([]uuid.UUID, racers)
	errs := parallel(racers, func(i int) error {
		res, err := w.resolve(in)
		ids[i] = res.Contact.ID
		return err
	})
	requireNoErrors(t, errs)
	for _, id := range ids {
		require.Equal(t, ids[0], id, "every racer got the same contact")
	}
	require.Equal(t, 1, w.count(t, `SELECT count(*) FROM contacts`))
	require.Equal(t, 1, w.count(t, `SELECT count(*) FROM contact_identities`))
	require.Equal(t, []string{"created"}, w.eventKinds(t, ids[0]), "exactly one created event: the losers wrote none")
}

func TestResolveRace_SameIdentityOnADeletedContactRestoresItOnce(t *testing.T) {
	w := newResolveWorld(t)
	in := contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "34600123456", MatchPhone: "+34600123456"}
	c := w.mustResolve(t, in).Contact
	w.do(t, func(ctx context.Context) error {
		_, _, err := w.repo.SoftDelete(ctx, c.ID, w.user, testNow)
		return err
	})
	errs := parallel(racers, func(int) error { _, err := w.resolve(in); return err })
	requireNoErrors(t, errs) // no deadlock, no error
	require.Equal(t, []string{"created", "restored_by_message"}, w.eventKinds(t, c.ID))
	require.Zero(t, w.count(t, `SELECT count(*) FROM contacts WHERE deleted_at IS NOT NULL`))
}

func TestResolveRace_SameIdentityOnAContactWithoutNameFillsItOnce(t *testing.T) {
	w := newResolveWorld(t)
	c := w.manual(t, nil, nil, str("+34600123456"))
	errs := parallel(racers, func(i int) error {
		_, err := w.resolve(contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "34600123456", MatchPhone: "+34600123456", ProfileName: fmt.Sprintf("Name %d", i)})
		return err
	})
	requireNoErrors(t, errs)
	var name string
	require.NoError(t, w.d.Pool.QueryRow(context.Background(), `SELECT name FROM contacts WHERE id = $1`, c.ID).Scan(&name))
	require.Regexp(t, `^Name \d+$`, name)
	require.Equal(t, 1, w.count(t, `SELECT count(*) FROM contacts`))
	// One writer won the name; the version moved once for it, never lost an update.
	require.Equal(t, 2, w.count(t, `SELECT version FROM contacts WHERE id = $1`, c.ID))
}

func TestResolveRace_NewIdentityWithAHintFindsTheManualContact(t *testing.T) {
	w := newResolveWorld(t)
	manual := w.manual(t, str("Ana"), nil, str("+34600123456"))
	ids := make([]uuid.UUID, racers)
	errs := parallel(racers, func(i int) error {
		res, err := w.resolve(contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "34600123456", MatchPhone: "+34600123456"})
		ids[i] = res.Contact.ID
		return err
	})
	requireNoErrors(t, errs)
	for _, id := range ids {
		require.Equal(t, manual.ID, id, "the manual contact, not a new one")
	}
	require.Equal(t, 1, w.count(t, `SELECT count(*) FROM contacts`))
	require.Equal(t, 1, w.count(t, `SELECT count(*) FROM contact_identities`))
}

func TestResolveRace_SamePhoneThroughTwoConnectionsMakesOneContact(t *testing.T) {
	w := newResolveWorld(t)
	ids := make([]uuid.UUID, racers)
	errs := parallel(racers, func(i int) error {
		conn := w.conn
		if i%2 == 1 {
			conn = w.conn2
		}
		res, err := w.resolve(contacts.ResolveInput{ConnectionID: conn, ExternalID: "34600123456", MatchPhone: "+34600123456"})
		ids[i] = res.Contact.ID
		return err
	})
	requireNoErrors(t, errs)
	for _, id := range ids {
		require.Equal(t, ids[0], id)
	}
	require.Equal(t, 1, w.count(t, `SELECT count(*) FROM contacts`))
	require.Equal(t, 2, w.count(t, `SELECT count(*) FROM contact_identities`))
}

func TestResolveRace_PhoneOfOneContactAndEmailOfAnotherMakesNoDuplicates(t *testing.T) {
	w := newResolveWorld(t)
	a := w.manual(t, str("A"), nil, str("+34600000001"))
	b := w.manual(t, str("B"), str("b@example.com"), nil)
	errs := parallel(racers, func(i int) error {
		// Half bring both hints; the other half only the email.
		in := contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "s1", MatchPhone: "+34600000001", MatchEmail: "b@example.com"}
		if i%2 == 1 {
			in = contacts.ResolveInput{ConnectionID: w.conn2, ExternalID: "s2", MatchEmail: "b@example.com"}
		}
		_, err := w.resolve(in)
		return err
	})
	requireNoErrors(t, errs)
	require.Equal(t, 2, w.count(t, `SELECT count(*) FROM contacts`))
	require.Equal(t, 1, w.count(t, `SELECT count(*) FROM contact_identities WHERE contact_id = $1`, a.ID))
	require.Equal(t, 1, w.count(t, `SELECT count(*) FROM contact_identities WHERE contact_id = $1`, b.ID))
}

func TestResolveRace_EraseInParallelNeverReturnsAnErasedContact(t *testing.T) {
	for rep := range 15 {
		w := newResolveWorld(t)
		in := contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "34600123456", MatchPhone: "+34600123456"}
		old := w.mustResolve(t, in).Contact

		results := make([]contacts.ResolveResult, 11)
		errs := parallel(11, func(i int) error {
			if i == 0 {
				return w.runner.WithTenant(w.ctx, func(ctx context.Context) error { return w.eraseIn(ctx, old.ID) })
			}
			res, err := w.resolve(in)
			results[i] = res
			return err
		})
		requireNoErrors(t, errs)
		for _, res := range results[1:] {
			require.Nil(t, res.Contact.ErasedAt, "rep %d: an erased contact was returned", rep)
		}
		// No identity points to an erased contact. If the erase ran after every message there is
		// no identity left (nobody wrote since); otherwise a message made a new live contact.
		require.Zero(t, w.count(t, `SELECT count(*) FROM contact_identities i JOIN contacts c ON c.id = i.contact_id WHERE c.erased_at IS NOT NULL`), "rep %d", rep)
		fresh := false
		for _, res := range results[1:] {
			fresh = fresh || res.Contact.ID != old.ID
		}
		want := 0
		if fresh {
			want = 1
		}
		require.Equal(t, want, w.count(t, `SELECT count(*) FROM contact_identities`), "rep %d", rep)
	}
}

func TestResolveRace_BlockingWhileMessagesArriveNeitherFailsNorRestores(t *testing.T) {
	w := newResolveWorld(t)
	in := contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "34600123456", MatchPhone: "+34600123456"}
	c := w.mustResolve(t, in).Contact
	errs := parallel(racers, func(i int) error {
		if i == 0 {
			return w.runner.WithTenant(w.ctx, func(ctx context.Context) error {
				if _, err := w.repo.GetContact(ctx, c.ID, app.LockUpdate); err != nil {
					return err
				}
				_, _, err := w.repo.Block(ctx, c.ID, w.user, nil, testNow)
				return err
			})
		}
		_, err := w.resolve(in)
		return err
	})
	requireNoErrors(t, errs)
	res := w.mustResolve(t, in)
	require.True(t, res.Blocked)
	blocked, err := w.isBlocked(c.ID)
	require.NoError(t, err)
	require.True(t, blocked)
}

func (w *resolveWorld) isBlocked(id uuid.UUID) (bool, error) {
	var b bool
	err := w.runner.WithTenant(w.ctx, func(ctx context.Context) error {
		var err error
		b, err = w.m.IsBlocked(ctx, id)
		return err
	})
	return b, err
}
