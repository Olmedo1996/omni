package app_test

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

var (
	discard = slog.New(slog.NewTextHandler(io.Discard, nil))
	t0      = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
)

// fakeTx runs fn directly: the fakes below need no transaction.
type fakeTx struct{ opened int }

func (f *fakeTx) WithTenant(ctx context.Context, fn func(context.Context) error) error {
	f.opened++
	return fn(ctx)
}

func (f *fakeTx) WithoutTenant(ctx context.Context, _ string, fn func(context.Context) error) error {
	f.opened++
	return fn(ctx)
}

func (f *fakeTx) ForUser(ctx context.Context, _ string, fn func(context.Context) error) error {
	f.opened++
	return fn(ctx)
}

type fixedClock struct{}

func (fixedClock) Now() time.Time { return t0 }

// fakeIdentity knows some users.
type fakeIdentity struct {
	app.Identity // nil: anything not overridden panics
	users        map[uuid.UUID]app.User
}

func (f fakeIdentity) UsersByIDsTx(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]app.User, error) {
	out := map[uuid.UUID]app.User{}
	for _, i := range ids {
		if u, ok := f.users[i]; ok {
			out[i] = u
		}
	}
	return out, nil
}

type fakeLimiter struct{ reject bool }

func (f fakeLimiter) Allow(context.Context, string, string) (bool, time.Duration) {
	return !f.reject, time.Minute
}

func newService(mutate func(*app.Deps)) (*app.Service, *fakeTx) {
	ftx := &fakeTx{}
	d := app.Deps{Tx: ftx, Limiter: fakeLimiter{}, Clock: fixedClock{}, IDs: id.Random{}, Logger: discard, TenantCreationEnabled: true}
	mutate(&d)
	return app.NewService(d), ftx
}
