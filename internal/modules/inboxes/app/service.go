package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Deps are the ports every use case shares.
type Deps struct {
	Auth        Authorizer
	Tx          TxRunner
	Repo        Repository
	Tenants     Tenants
	Users       Users
	Connections Connections
	Limiter     RateLimiter
	// Assignment is set late with UseAssignment (spec 0027); nil until then.
	Assignment Assignment
	Clock      clock.Clock
	IDs        id.Generator
	Logger     *slog.Logger
}

// Service holds the inbox use cases, one file each.
type Service struct {
	d Deps
	// oauth and oauthOrigin are set by UseEmailOAuth (spec 0044).
	oauth       EmailOAuth
	oauthOrigin string
}

// NewService returns the use cases over d.
func NewService(d Deps) *Service { return &Service{d: d} }

func (s *Service) now() time.Time { return s.d.Clock.Now() }

// UseAssignment sets who is told about changes that matter to automatic assignment.
func (s *Service) UseAssignment(a Assignment) { s.d.Assignment = a }

// RateLimiter spends one event of a policy for a value (the company).
type RateLimiter interface {
	Allow(ctx context.Context, policy, value string) (bool, time.Duration)
}
