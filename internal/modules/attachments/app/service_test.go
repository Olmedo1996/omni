package app_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/attachments/app"
	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

var (
	png   = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 64)...)
	zip   = append([]byte("PK\x03\x04"), bytes.Repeat([]byte{0}, 64)...)
	html  = []byte("<!DOCTYPE html><html><body>hi</body></html>")
	now   = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	tenA  = uuid.MustParse("00000000-0000-7000-8000-00000000000a")
	convA = uuid.MustParse("00000000-0000-7000-8000-0000000000c1")
	msgA  = uuid.MustParse("00000000-0000-7000-8000-0000000000e1")
	userA = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")
)

type fakeTx struct{}

func (fakeTx) WithTenant(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}
func (fakeTx) WithoutTenant(ctx context.Context, _ string, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

type fakeRepo struct {
	mu        sync.Mutex
	rows      map[uuid.UUID]domain.Attachment
	deletions []string
}

func newRepo() *fakeRepo { return &fakeRepo{rows: map[uuid.UUID]domain.Attachment{}} }

func (r *fakeRepo) Insert(_ context.Context, a domain.Attachment) (domain.Attachment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows[a.ID] = a
	return a, nil
}

func (r *fakeRepo) Get(_ context.Context, tenant, id uuid.UUID) (domain.Attachment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.rows[id]
	if !ok || a.TenantID != tenant {
		return domain.Attachment{}, domain.ErrNotFound
	}
	return a, nil
}

func (r *fakeRepo) Link(_ context.Context, p app.LinkParams) ([]uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []uuid.UUID
	for i, id := range p.IDs {
		a, ok := r.rows[id]
		if !ok || a.MessageID != nil || a.Status != domain.StatusReady || *a.UploadedByID != p.ByID {
			continue
		}
		msg, conv, pos := p.MessageID, p.ConversationID, i
		a.MessageID, a.ConversationID, a.Position = &msg, &conv, &pos
		r.rows[id] = a
		out = append(out, id)
	}
	return out, nil
}

func (r *fakeRepo) ListByMessages(_ context.Context, _ uuid.UUID, messages []uuid.UUID) ([]domain.Attachment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Attachment
	for _, a := range r.rows {
		for _, m := range messages {
			if a.MessageID != nil && *a.MessageID == m {
				out = append(out, a)
			}
		}
	}
	return out, nil
}

func (r *fakeRepo) DeleteFilesOfMessage(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) (int64, error) {
	return 0, nil
}

func (r *fakeRepo) DeleteForMessage(_ context.Context, _ uuid.UUID, message uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, a := range r.rows {
		if a.MessageID != nil && *a.MessageID == message {
			delete(r.rows, id)
		}
	}
	return nil
}

func (r *fakeRepo) set(id uuid.UUID, fn func(a *domain.Attachment)) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.rows[id]
	if !ok || a.Status != domain.StatusPending {
		return false
	}
	fn(&a)
	r.rows[id] = a
	return true
}

func (r *fakeRepo) MarkReady(_ context.Context, _, id uuid.UUID, rd app.Ready, _ time.Time) (bool, error) {
	return r.set(id, func(a *domain.Attachment) {
		a.Status, a.Kind, a.ContentType, a.SizeBytes, a.SHA256, a.Filename = domain.StatusReady, rd.Kind, rd.ContentType, rd.Size, rd.SHA256, rd.Filename
	}), nil
}

func (r *fakeRepo) MarkFailed(_ context.Context, _, id uuid.UUID, reason string, _ time.Time) (bool, error) {
	return r.set(id, func(a *domain.Attachment) { a.Status, a.FailureReason = domain.StatusFailed, &reason }), nil
}

func (r *fakeRepo) SentFileExists(context.Context, uuid.UUID, string) (bool, error) {
	return false, nil
}

func (r *fakeRepo) SetProviderMessageID(context.Context, uuid.UUID, uuid.UUID, string, time.Time) error {
	return nil
}

func (r *fakeRepo) DeleteUnsent(context.Context, uuid.UUID, time.Time, int) (int64, error) {
	return 0, nil
}
func (r *fakeRepo) ListTenantIDs(context.Context) ([]uuid.UUID, error) { return []uuid.UUID{tenA}, nil }

func (r *fakeRepo) ListDeletions(_ context.Context, limit int) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.deletions[:min(limit, len(r.deletions))], nil
}

func (r *fakeRepo) DeleteDeletion(_ context.Context, key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, k := range r.deletions {
		if k == key {
			r.deletions = append(r.deletions[:i], r.deletions[i+1:]...)
			break
		}
	}
	return nil
}

type fakeStore struct {
	mu      sync.Mutex
	objects map[string][]byte
	fail    error
	presign bool
}

func newStore() *fakeStore { return &fakeStore{objects: map[string][]byte{}} }

func (s *fakeStore) Put(_ context.Context, key string, body io.Reader, size int64, _ string) error {
	if s.fail != nil {
		return s.fail
	}
	b, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	if int64(len(b)) != size {
		return errors.New("size mismatch")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = b
	return nil
}

func (s *fakeStore) Get(_ context.Context, key, _ string) (app.Object, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.objects[key]
	if !ok {
		return app.Object{}, domain.ErrNotFound
	}
	return app.Object{Body: io.NopCloser(bytes.NewReader(b)), Size: int64(len(b)), Length: int64(len(b))}, nil
}

func (s *fakeStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}

func (s *fakeStore) CanPresign() bool { return s.presign }

func (s *fakeStore) PresignGet(_ context.Context, key, _, _ string, _ time.Duration) (string, error) {
	return "https://files.example/" + key, nil
}

type fakeJobs struct{ queued []uuid.UUID }

func (j *fakeJobs) Fetch(_ context.Context, _, attachment, _ uuid.UUID, _ []domain.Kind) error {
	j.queued = append(j.queued, attachment)
	return nil
}

type fakeFetcher struct {
	body []byte
	err  error
}

func (f fakeFetcher) Fetch(context.Context, uuid.UUID, string) (app.Media, error) {
	if f.err != nil {
		return app.Media{}, f.err
	}
	return app.Media{Body: io.NopCloser(bytes.NewReader(f.body))}, nil
}

type fakeNotifier struct{ messages []uuid.UUID }

func (n *fakeNotifier) MessageUpdated(_ context.Context, _, message uuid.UUID) error {
	n.messages = append(n.messages, message)
	return nil
}

type env struct {
	svc      *app.Service
	repo     *fakeRepo
	store    *fakeStore
	jobs     *fakeJobs
	notifier *fakeNotifier
}

func newEnv(t *testing.T, fetch fakeFetcher) env {
	t.Helper()
	e := env{repo: newRepo(), store: newStore(), jobs: &fakeJobs{}, notifier: &fakeNotifier{}}
	e.svc = app.NewService(app.Deps{
		Tx: fakeTx{}, Repo: e.repo, Store: e.store, Fetchers: fetch, Jobs: e.jobs, Notifier: e.notifier,
		Clock: clock.Fixed(now), IDs: id.Random{}, MaxBytes: 1024, TempDir: t.TempDir(),
	})
	return e
}

func upload(e env, body []byte, name string, accept []domain.Kind) (domain.Attachment, error) {
	conv := convA
	return e.svc.Upload(context.Background(), app.UploadInput{
		TenantID: tenA, ByType: domain.ByUser, ByID: userA, ConversationID: &conv, Accept: accept,
		Filename: name, Body: bytes.NewReader(body),
	})
}

func TestUploadStoresAReadyFileUnderItsKey(t *testing.T) {
	e := newEnv(t, fakeFetcher{})
	a, err := upload(e, png, "../../foto.png", nil)
	require.NoError(t, err)
	require.Equal(t, domain.StatusReady, a.Status)
	require.Equal(t, domain.KindImage, a.Kind)
	require.Equal(t, "image/png", a.ContentType)
	require.Equal(t, "foto.png", a.Filename)
	require.Len(t, a.SHA256, 32)
	require.Equal(t, png, e.store.objects["t/"+tenA.String()+"/a/"+a.ID.String()])
}

func TestUploadRefusesWhatOmniDoesNotTake(t *testing.T) {
	e := newEnv(t, fakeFetcher{})
	_, err := upload(e, bytes.Repeat([]byte("a"), 1025), "big.txt", nil)
	var tooLarge *domain.TooLargeError
	require.ErrorAs(t, err, &tooLarge)
	require.EqualValues(t, 1024, tooLarge.MaxBytes)

	_, err = upload(e, html, "x.png", nil)
	require.ErrorIs(t, err, domain.ErrTypeNotAllowed)

	_, err = upload(e, zip, "x.zip", []domain.Kind{domain.KindImage})
	require.ErrorIs(t, err, domain.ErrKindNotAccepted)

	_, err = upload(e, nil, "x.txt", nil)
	require.ErrorIs(t, err, domain.ErrEmpty)
	require.Empty(t, e.store.objects)
}

func TestUploadRunsTheCheckFirstAndNeedsStorage(t *testing.T) {
	e := newEnv(t, fakeFetcher{})
	conv := convA
	_, err := e.svc.Upload(context.Background(), app.UploadInput{
		TenantID: tenA, ByType: domain.ByUser, ByID: userA, ConversationID: &conv, Body: bytes.NewReader(png),
		Check: func(context.Context) error { return domain.ErrNotFound },
	})
	require.ErrorIs(t, err, domain.ErrNotFound)

	e.store.fail = errors.New("s3 down")
	_, err = upload(e, png, "a.png", nil)
	require.ErrorIs(t, err, domain.ErrStorageUnavailable)
}

func TestLinkTiesEveryUploadOrNone(t *testing.T) {
	e := newEnv(t, fakeFetcher{})
	a, err := upload(e, png, "a.png", nil)
	require.NoError(t, err)
	_, err = upload(e, png, "b.png", nil)
	require.NoError(t, err)

	in := app.LinkInput{TenantID: tenA, MessageID: msgA, ConversationID: convA, ByType: domain.ByUser, ByID: userA}
	in.IDs = []uuid.UUID{a.ID, a.ID}
	_, err = e.svc.Link(context.Background(), in)
	require.ErrorIs(t, err, domain.ErrNotAvailable, "the same upload twice")

	in.IDs = []uuid.UUID{a.ID, uuid.New()}
	_, err = e.svc.Link(context.Background(), in)
	require.ErrorIs(t, err, domain.ErrNotAvailable, "an unknown upload")

	in.IDs = make([]uuid.UUID, domain.MaxPerMessage+1)
	_, err = e.svc.Link(context.Background(), in)
	require.ErrorIs(t, err, domain.ErrTooMany)

	e2 := newEnv(t, fakeFetcher{})
	a, _ = upload(e2, png, "a.png", nil)
	b, _ := upload(e2, png, "b.png", nil)
	in.IDs = []uuid.UUID{b.ID, a.ID}
	got, err := e2.svc.Link(context.Background(), in)
	require.NoError(t, err)
	require.Len(t, got, 2)
}

func TestCreateIncomingQueuesOnlyWhatTheInboxTakes(t *testing.T) {
	e := newEnv(t, fakeFetcher{})
	ctx := context.Background()
	got, err := e.svc.CreateIncoming(ctx, app.IncomingInput{
		TenantID: tenA, ConversationID: convA, MessageID: msgA, ConnectionID: uuid.New(),
		Accept: []domain.Kind{domain.KindImage, domain.KindDocument},
		Files: []app.IncomingFile{
			{Ref: "m1", ContentType: "image/jpeg"},
			{Ref: "m2", ContentType: "application/zip", Filename: "datos.zip"},
			{Ref: "m3", ContentType: "application/pdf", Size: 5000},
		},
	})
	require.NoError(t, err)
	require.Len(t, got, 3)
	require.Equal(t, domain.StatusPending, got[0].Status)
	require.Equal(t, domain.StatusFailed, got[1].Status)
	require.Equal(t, domain.ReasonKindNotAccepted, *got[1].FailureReason)
	require.Equal(t, domain.ReasonTooLarge, *got[2].FailureReason)
	require.Equal(t, []uuid.UUID{got[0].ID}, e.jobs.queued)
	require.Equal(t, 0, *got[0].Position)
	require.Equal(t, 2, *got[2].Position)
}

func incoming(t *testing.T, e env) domain.Attachment {
	t.Helper()
	got, err := e.svc.CreateIncoming(context.Background(), app.IncomingInput{
		TenantID: tenA, ConversationID: convA, MessageID: msgA, ConnectionID: uuid.New(),
		Files: []app.IncomingFile{{Ref: "m1", ContentType: "image/jpeg", Filename: "foto.jpg"}},
	})
	require.NoError(t, err)
	return got[0]
}

func fetch(e env, a domain.Attachment, last bool) error {
	ctx := ptenancy.WithTenantID(context.Background(), tenA)
	return e.svc.Fetch(ctx, app.FetchInput{TenantID: tenA, AttachmentID: a.ID, ConnectionID: uuid.New(), Last: last})
}

func TestFetchStoresTheFileAndAnnouncesTheMessage(t *testing.T) {
	e := newEnv(t, fakeFetcher{body: png})
	a := incoming(t, e)
	require.NoError(t, fetch(e, a, false))
	got, _ := e.repo.Get(context.Background(), tenA, a.ID)
	require.Equal(t, domain.StatusReady, got.Status)
	require.Equal(t, "image/png", got.ContentType, "the detected type wins over the declared one")
	require.Equal(t, []uuid.UUID{msgA}, e.notifier.messages)
	require.Contains(t, e.store.objects, a.Key())

	require.NoError(t, fetch(e, a, false), "a repeated job does nothing")
	require.Len(t, e.notifier.messages, 1)
}

func TestFetchNamesAFileThatCameWithoutOne(t *testing.T) {
	e := newEnv(t, fakeFetcher{body: png})
	got, err := e.svc.CreateIncoming(context.Background(), app.IncomingInput{
		TenantID: tenA, ConversationID: convA, MessageID: msgA, ConnectionID: uuid.New(),
		Files: []app.IncomingFile{{Ref: "m1", ContentType: "image/jpeg"}},
	})
	require.NoError(t, err)
	require.NoError(t, fetch(e, got[0], false))
	a, _ := e.repo.Get(context.Background(), tenA, got[0].ID)
	require.Equal(t, "image.png", a.Filename, "a WhatsApp photo has no name: it gets its kind and type")
}

func TestFetchFailures(t *testing.T) {
	cases := []struct {
		name   string
		f      fakeFetcher
		last   bool
		reason string
		retry  bool
	}{
		{name: "gone", f: fakeFetcher{err: domain.ErrMediaGone}, reason: domain.ReasonUnavailable},
		{name: "provider says too large", f: fakeFetcher{err: &domain.TooLargeError{MaxBytes: 20}}, reason: domain.ReasonTooLarge},
		{name: "too large", f: fakeFetcher{body: bytes.Repeat([]byte("a"), 2000)}, reason: domain.ReasonTooLarge},
		{name: "not allowed", f: fakeFetcher{body: html}, reason: domain.ReasonTypeNotAllowed},
		{name: "network, retry", f: fakeFetcher{err: errors.New("timeout")}, retry: true},
		{name: "network, last attempt", f: fakeFetcher{err: errors.New("timeout")}, last: true, reason: domain.ReasonUnavailable},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, tt.f)
			a := incoming(t, e)
			err := fetch(e, a, tt.last)
			got, _ := e.repo.Get(context.Background(), tenA, a.ID)
			if tt.retry {
				require.Error(t, err)
				require.Equal(t, domain.StatusPending, got.Status)
				return
			}
			require.NoError(t, err)
			require.Equal(t, domain.StatusFailed, got.Status)
			require.Equal(t, tt.reason, *got.FailureReason)
			require.Equal(t, []uuid.UUID{msgA}, e.notifier.messages)
		})
	}
}

func TestFetchRefusesAnotherCompany(t *testing.T) {
	e := newEnv(t, fakeFetcher{body: png})
	a := incoming(t, e)
	ctx := ptenancy.WithTenantID(context.Background(), uuid.New())
	err := e.svc.Fetch(ctx, app.FetchInput{TenantID: tenA, AttachmentID: a.ID})
	require.ErrorIs(t, err, domain.ErrJobTenantMismatch)
}

func TestOpenServesOrRedirects(t *testing.T) {
	e := newEnv(t, fakeFetcher{})
	a, err := upload(e, []byte("hola, mundo"), "notas.txt", nil)
	require.NoError(t, err)

	c, err := e.svc.Open(context.Background(), tenA, a.ID, "", nil)
	require.NoError(t, err)
	require.NotNil(t, c.Object)
	require.True(t, strings.HasPrefix(c.Disposition, "attachment;"), c.Disposition)

	e.store.presign = true
	c, err = e.svc.Open(context.Background(), tenA, a.ID, "", nil)
	require.NoError(t, err)
	require.Equal(t, "https://files.example/"+a.Key(), c.URL)

	_, err = e.svc.Open(context.Background(), tenA, a.ID, "", func(context.Context, domain.Attachment) error {
		return domain.ErrNotFound
	})
	require.ErrorIs(t, err, domain.ErrNotFound)

	_, err = e.svc.Open(context.Background(), uuid.New(), a.ID, "", nil)
	require.ErrorIs(t, err, domain.ErrNotFound, "another company")

	p := incoming(t, e)
	_, err = e.svc.Open(context.Background(), tenA, p.ID, "", nil)
	require.ErrorIs(t, err, domain.ErrNotReady)
}

func TestSweepRemovesTheFilesOfDeletedAttachments(t *testing.T) {
	e := newEnv(t, fakeFetcher{})
	a, err := upload(e, png, "a.png", nil)
	require.NoError(t, err)
	e.repo.deletions = []string{a.Key()}
	_, err = e.svc.Sweep(context.Background())
	require.NoError(t, err)
	require.Empty(t, e.store.objects)
	require.Empty(t, e.repo.deletions)
}
