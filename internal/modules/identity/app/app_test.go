package app_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// fakeUsers is an in-memory Users port keyed by email, like the real UNIQUE(email).
type fakeUsers struct {
	byEmail map[string]domain.User
	err     error
}

func newFakeUsers() *fakeUsers { return &fakeUsers{byEmail: map[string]domain.User{}} }

func (f *fakeUsers) GetByID(_ context.Context, id uuid.UUID) (domain.User, error) {
	if f.err != nil {
		return domain.User{}, f.err
	}
	for _, u := range f.byEmail {
		if u.ID == id {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrUserNotFound
}

func (f *fakeUsers) UpsertDevUser(_ context.Context, u domain.User) (domain.User, error) {
	if f.err != nil {
		return domain.User{}, f.err
	}
	if existing, ok := f.byEmail[u.Email]; ok {
		return existing, nil
	}
	f.byEmail[u.Email] = u
	return u, nil
}

func TestGetMe(t *testing.T) {
	ctx := context.Background()
	users := newFakeUsers()
	ana := domain.User{ID: uuid.New(), Email: "ana@example.com", DisplayName: "Ana"}
	users.byEmail[ana.Email] = ana
	uc := app.NewGetMe(users)

	got, err := uc.Execute(ctx, ana.ID)
	require.NoError(t, err)
	require.Equal(t, ana, got)

	_, err = uc.Execute(ctx, uuid.New())
	require.ErrorIs(t, err, domain.ErrUserNotFound)
}

func TestEnsureDevUser_Idempotent(t *testing.T) {
	ctx := context.Background()
	users := newFakeUsers()
	first := uuid.MustParse("0190c8a2-0000-7000-8000-000000000001")
	second := uuid.MustParse("0190c8a2-0000-7000-8000-000000000002")
	uc := app.NewEnsureDevUser(users, id.Fixed(first, second))

	u1, err := uc.Execute(ctx)
	require.NoError(t, err)
	require.Equal(t, first, u1.ID)
	require.Equal(t, app.DevUserEmail, u1.Email)
	require.Equal(t, app.DevUserDisplayName, u1.DisplayName)

	u2, err := uc.Execute(ctx)
	require.NoError(t, err)
	require.Equal(t, first, u2.ID, "the second call finds the existing user instead of using a new id")
	require.Len(t, users.byEmail, 1)
}
