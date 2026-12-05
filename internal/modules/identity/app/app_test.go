package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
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
	uc := app.NewEnsureDevUser(users, func() (uuid.UUID, error) { return uuid.New(), nil })

	first, err := uc.Execute(ctx)
	require.NoError(t, err)
	require.Equal(t, app.DevUserEmail, first.Email)
	require.Equal(t, app.DevUserDisplayName, first.DisplayName)

	second, err := uc.Execute(ctx)
	require.NoError(t, err)
	require.Equal(t, first.ID, second.ID)
	require.Len(t, users.byEmail, 1)
}

func TestEnsureDevUser_IDError(t *testing.T) {
	uc := app.NewEnsureDevUser(newFakeUsers(), func() (uuid.UUID, error) { return uuid.Nil, errors.New("no entropy") })
	_, err := uc.Execute(context.Background())
	require.Error(t, err)
}
