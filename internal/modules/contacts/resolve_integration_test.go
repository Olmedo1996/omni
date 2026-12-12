//go:build integration

package contacts_test

import (
	"bytes"
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/contacts/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// ResolveByIdentity against PostgreSQL with the application role omni_app (the role of
// production: row level security on, no DELETE on history). The race tests start every
// call at once from its own transaction, as message ingestion does.

var testNow = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

type resolveWorld struct {
	d      *testdb.DB
	m      *contacts.Module
	runner *tx.Runner
	repo   postgres.Repo
	tenant uuid.UUID
	other  uuid.UUID
	user   uuid.UUID
	conn   uuid.UUID
	conn2  uuid.UUID
	otherC uuid.UUID
	ctx    context.Context
	logs   *bytes.Buffer
}

func newResolveWorld(t *testing.T) *resolveWorld {
	t.Helper()
	ctx := context.Background()
	w := &resolveWorld{d: testdb.NewMigrated(t), tenant: uuid.New(), other: uuid.New(), user: uuid.New(), conn: uuid.New(), conn2: uuid.New(), otherC: uuid.New()}
	w.logs = &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(w.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	w.runner = tx.NewRunner(w.d.AppPool, logger)
	w.m = contacts.New(contacts.Deps{Pool: w.d.AppPool, Logger: logger})
	for _, id := range []uuid.UUID{w.tenant, w.other} {
		_, err := w.d.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'T')`, id)
		require.NoError(t, err)
	}
	_, err := w.d.Pool.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES ($1, 'u@example.com', 'U')`, w.user)
	require.NoError(t, err)
	for conn, tenant := range map[uuid.UUID]uuid.UUID{w.conn: w.tenant, w.conn2: w.tenant, w.otherC: w.other} {
		_, err := w.d.Pool.Exec(ctx, `INSERT INTO channel_connections (id, tenant_id, provider, external_id, status, connected_at, disconnected_at)
			VALUES ($1, $2, 'dev_fake', $3, 'disconnected', now(), now())`, conn, tenant, "acct-"+conn.String())
		require.NoError(t, err)
	}
	w.ctx = ptenancy.WithTenantID(ctx, w.tenant)
	return w
}

// resolve runs ResolveByIdentity in its own committed transaction.
func (w *resolveWorld) resolve(in contacts.ResolveInput) (contacts.ResolveResult, error) {
	var res contacts.ResolveResult
	err := w.runner.WithTenant(w.ctx, func(ctx context.Context) error {
		var err error
		res, err = w.m.ResolveByIdentity(ctx, in)
		return err
	})
	return res, err
}

func (w *resolveWorld) mustResolve(t *testing.T, in contacts.ResolveInput) contacts.ResolveResult {
	t.Helper()
	res, err := w.resolve(in)
	require.NoError(t, err)
	return res
}

// do runs fn in a committed transaction of the company.
func (w *resolveWorld) do(t *testing.T, fn func(ctx context.Context) error) {
	t.Helper()
	require.NoError(t, w.runner.WithTenant(w.ctx, fn))
}

func (w *resolveWorld) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, w.d.Pool.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

func (w *resolveWorld) manual(t *testing.T, name, email, phone *string) domain.Contact {
	t.Helper()
	var c domain.Contact
	w.do(t, func(ctx context.Context) error {
		var err error
		c, _, err = w.repo.InsertContact(ctx, app.NewContact{ID: uuid.New(), Name: name, Email: email, Phone: phone, CreatedBy: &w.user, Now: testNow})
		return err
	})
	return c
}

func (w *resolveWorld) eventKinds(t *testing.T, contact uuid.UUID) []string {
	t.Helper()
	rows, err := w.d.Pool.Query(context.Background(), `SELECT kind FROM contact_events WHERE contact_id = $1 ORDER BY created_at, id`, contact)
	require.NoError(t, err)
	defer rows.Close()
	var kinds []string
	for rows.Next() {
		var k string
		require.NoError(t, rows.Scan(&k))
		kinds = append(kinds, k)
	}
	return kinds
}

// parallel runs fn n times at once and returns the errors.
func parallel(n int, fn func(i int) error) []error {
	start := make(chan struct{})
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn(i)
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

func requireNoErrors(t *testing.T, errs []error) {
	t.Helper()
	for _, err := range errs {
		require.NoError(t, err)
	}
}

func str(s string) *string { return &s }

func TestResolve_CreatesOnceAndFindsAgain(t *testing.T) {
	w := newResolveWorld(t)
	in := contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "34600123456", MatchPhone: "+34 600 123 456", ProfileName: "  Ana  "}

	first := w.mustResolve(t, in)
	require.True(t, first.Created)
	require.Equal(t, "Ana", *first.Contact.Name)
	require.Equal(t, "+34600123456", *first.Contact.Phone)
	require.Nil(t, first.Contact.Email)

	again := w.mustResolve(t, in)
	require.False(t, again.Created)
	require.Equal(t, first.Contact.ID, again.Contact.ID)

	require.Equal(t, 1, w.count(t, `SELECT count(*) FROM contacts`))
	require.Equal(t, 1, w.count(t, `SELECT count(*) FROM contact_identities`))
	require.Equal(t, []string{"created"}, w.eventKinds(t, first.Contact.ID))
}

func TestResolve_AttachesToAContactCreatedByHand(t *testing.T) {
	w := newResolveWorld(t)
	manual := w.manual(t, str("Ana Pérez"), str("ana@example.com"), str("+34600123456"))

	byPhone := w.mustResolve(t, contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "34600123456", MatchPhone: "600123456 ", ProfileName: "ignored"})
	require.NotEqual(t, manual.ID, byPhone.Contact.ID, "a number without country code is never guessed")

	byPhone = w.mustResolve(t, contacts.ResolveInput{ConnectionID: w.conn2, ExternalID: "34600123456", MatchPhone: "+34 600-123-456", ProfileName: "Whats Name"})
	require.Equal(t, manual.ID, byPhone.Contact.ID)
	require.False(t, byPhone.Created)
	require.Equal(t, "Ana Pérez", *byPhone.Contact.Name, "a name is never overwritten")

	byEmail := w.mustResolve(t, contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "ana-mail", MatchEmail: " ANA@example.com "})
	require.Equal(t, manual.ID, byEmail.Contact.ID)

	require.Equal(t, 2, w.count(t, `SELECT count(*) FROM contact_identities WHERE contact_id = $1`, manual.ID))
	require.Empty(t, w.eventKinds(t, manual.ID), "attaching an identity is not a change of the contact")
}

func TestResolve_TwoHintsToDifferentContactsThePhoneWins(t *testing.T) {
	w := newResolveWorld(t)
	byPhone := w.manual(t, str("Phone owner"), nil, str("+34600123456"))
	byEmail := w.manual(t, str("Email owner"), str("x@example.com"), nil)

	res := w.mustResolve(t, contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "s", MatchPhone: "+34600123456", MatchEmail: "x@example.com"})
	require.Equal(t, byPhone.ID, res.Contact.ID)
	require.NotEqual(t, byEmail.ID, res.Contact.ID)
}

func TestResolve_FillsAMissingNameOnly(t *testing.T) {
	w := newResolveWorld(t)
	noName := w.manual(t, nil, nil, str("+34600000001"))
	res := w.mustResolve(t, contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "1", MatchPhone: "+34600000001", ProfileName: "Provider Name"})
	require.Equal(t, noName.ID, res.Contact.ID)
	require.Equal(t, "Provider Name", *res.Contact.Name)

	res = w.mustResolve(t, contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "1", ProfileName: "Changed Later"})
	require.Equal(t, "Provider Name", *res.Contact.Name)

	// A name with control characters is dropped; the contact is still created.
	res = w.mustResolve(t, contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "2", ProfileName: "Bad\x00Name"})
	require.True(t, res.Created)
	require.Nil(t, res.Contact.Name)
}

func TestResolve_RejectsUnusableInput(t *testing.T) {
	w := newResolveWorld(t)
	for _, id := range []string{"", string(make([]rune, 256)), "bad\x00id"} {
		_, err := w.resolve(contacts.ResolveInput{ConnectionID: w.conn, ExternalID: id})
		require.ErrorIs(t, err, contacts.ErrInvalidExternalID, "%q", id)
	}
	// A connection of another company is a typed error, not a 500.
	_, err := w.resolve(contacts.ResolveInput{ConnectionID: w.otherC, ExternalID: "x"})
	require.ErrorIs(t, err, contacts.ErrConnectionNotInTenant)
	require.Zero(t, w.count(t, `SELECT count(*) FROM contacts`), "nothing was left behind")

	// Without a transaction it refuses.
	_, err = w.m.ResolveByIdentity(w.ctx, contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "x"})
	require.ErrorIs(t, err, tx.ErrNoTx)
}

func TestResolve_ADeletedContactComesBackUnlessBlocked(t *testing.T) {
	w := newResolveWorld(t)
	in := contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "34600123456", MatchPhone: "+34600123456"}
	c := w.mustResolve(t, in).Contact
	w.do(t, func(ctx context.Context) error {
		_, _, err := w.repo.SoftDelete(ctx, c.ID, w.user, testNow)
		return err
	})

	res := w.mustResolve(t, in)
	require.True(t, res.Restored)
	require.False(t, res.Blocked)
	require.Nil(t, res.Contact.DeletedAt)
	require.Equal(t, []string{"created", "restored_by_message"}, w.eventKinds(t, c.ID))

	// Blocked and then deleted: stays deleted, the message is to be discarded, nothing changes.
	w.do(t, func(ctx context.Context) error {
		if _, _, err := w.repo.Block(ctx, c.ID, w.user, nil, testNow); err != nil {
			return err
		}
		_, _, err := w.repo.SoftDelete(ctx, c.ID, w.user, testNow)
		return err
	})
	res = w.mustResolve(t, in)
	require.True(t, res.Blocked)
	require.False(t, res.Restored)
	require.NotNil(t, res.Contact.DeletedAt)
	require.Len(t, w.eventKinds(t, c.ID), 2)
}

func TestResolve_AnErasedContactsNumberStartsAFreshContact(t *testing.T) {
	w := newResolveWorld(t)
	in := contacts.ResolveInput{ConnectionID: w.conn, ExternalID: "34600123456", MatchPhone: "+34600123456"}
	old := w.mustResolve(t, in).Contact
	w.erase(t, old.ID)

	res := w.mustResolve(t, in)
	require.True(t, res.Created)
	require.NotEqual(t, old.ID, res.Contact.ID, "an erased contact is never returned")
	require.Equal(t, 1, w.count(t, `SELECT count(*) FROM contact_identities`))
}

// erase does what the erase use case will: lock, anonymise, delete notes and identities.
func (w *resolveWorld) erase(t *testing.T, id uuid.UUID) {
	t.Helper()
	w.do(t, func(ctx context.Context) error { return w.eraseIn(ctx, id) })
}

func (w *resolveWorld) eraseIn(ctx context.Context, id uuid.UUID) error {
	if _, err := w.repo.GetContact(ctx, id, app.LockUpdate); err != nil {
		return err
	}
	if _, _, err := w.repo.Erase(ctx, id, w.user, testNow); err != nil {
		return err
	}
	if err := w.repo.DeleteNotes(ctx, id); err != nil {
		return err
	}
	return w.repo.DeleteIdentities(ctx, id)
}

// A failed resolve (a connection of another company, a duplicate) must not leave the
// identifier, the email, the phone or the name in the logs: the database error carries them.
func TestResolve_FailuresNeverLogPersonalData(t *testing.T) {
	w := newResolveWorld(t)
	name := "Zelda Unlogged"
	_, err := w.resolve(contacts.ResolveInput{ConnectionID: w.otherC, ExternalID: "34699111222", MatchPhone: "+34699111222", MatchEmail: "zelda.unlogged@example.com", ProfileName: name})
	require.ErrorIs(t, err, contacts.ErrConnectionNotInTenant)
	// Force the raw 23503: the identity of a connection that does not exist at all.
	_, err = w.resolve(contacts.ResolveInput{ConnectionID: uuid.New(), ExternalID: "34699111222", MatchPhone: "+34699111222", MatchEmail: "zelda.unlogged@example.com", ProfileName: name})
	require.Error(t, err)
	// And a duplicate by hand.
	w.manual(t, nil, str("dup.unlogged@example.com"), nil)
	second := w.manual(t, nil, str("other.unlogged@example.com"), nil)
	err = w.runner.WithTenant(w.ctx, func(ctx context.Context) error {
		_, err := w.repo.UpdateContact(ctx, app.ContactChange{ID: second.ID, Version: second.Version, Email: str("dup.unlogged@example.com"), Now: testNow})
		return err
	})
	require.ErrorIs(t, err, domain.ErrDuplicateEmail)

	for _, secret := range []string{"Zelda", "zelda.unlogged", "34699111222", "dup.unlogged"} {
		require.NotContains(t, w.logs.String(), secret)
	}
	require.Zero(t, w.count(t, `SELECT count(*) FROM contact_identities WHERE external_id = '34699111222'`))
}
