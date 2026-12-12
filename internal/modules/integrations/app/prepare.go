package app

import (
	"context"
	"errors"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

var tracer = otel.Tracer("github.com/Olmedo1996/omni/internal/modules/integrations")

// Prepared is an account the provider accepted the shape of. Only Prepare makes one, so
// Verify and Connect never work with data nobody validated. It holds credentials in
// memory only for the time of the request.
type Prepared struct {
	provider string
	account  domain.Account
}

// Provider is the key of the provider.
func (p Prepared) Provider() string { return p.provider }

// ExternalID is the canonical account id.
func (p Prepared) ExternalID() string { return p.account.ExternalID }

// String and GoString keep credentials out of logs and %v dumps.
func (p Prepared) String() string { return "integrations.Prepared(redacted)" }

// GoString keeps credentials out of %#v dumps.
func (p Prepared) GoString() string { return p.String() }

// Prepare validates and normalises what a person typed, with no network: unknown
// provider, missing or unknown fields, and the provider's own rules. Then it checks, in a
// short read of its own, whether the company already has the account connected. That
// check only sees the company's own rows (row level security); whether another company
// has the account is learned when connecting, from the unique index. The transaction
// ends before this returns, so the caller can verify with the provider afterwards.
func (s *Service) Prepare(ctx context.Context, provider string, config, credentials map[string]string) (Prepared, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return Prepared{}, ptenancy.ErrNoTenant
	}
	p, ok := s.d.Registry.Lookup(provider)
	if !ok {
		return Prepared{}, domain.ErrUnknownProvider
	}
	if err := domain.ValidateFields(p.Fields(), config, credentials); err != nil {
		return Prepared{}, err
	}
	acct, err := p.Normalize(config, credentials)
	if err != nil {
		return Prepared{}, err
	}
	if acct.ExternalID == "" || len(acct.ExternalID) > 255 {
		return Prepared{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "config", Code: "invalid"}}}
	}
	out := Prepared{provider: provider, account: acct}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		existing, err := s.d.Repo.ActiveByAccount(ctx, tenant, provider, acct.ExternalID)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return nil
		case err != nil:
			return err
		}
		return &domain.AccountInUseError{ConnectionID: existing}
	})
	if err != nil {
		return Prepared{}, err
	}
	return out, nil
}

// Verify asks the provider whether the credentials are valid. It uses the network, so
// ctx must carry no transaction: a call with one open is a programming error and fails
// before touching the provider (spec 0008: no network inside a transaction). Whatever the
// provider says is cut down to ErrRejected or ErrUnavailable: its text never travels.
func (s *Service) Verify(ctx context.Context, p Prepared) error {
	if _, inTx, _ := tx.Scope(ctx); inTx {
		return errors.New("integrations: Verify called inside a transaction")
	}
	prov, ok := s.d.Registry.Lookup(p.provider)
	if !ok {
		return domain.ErrUnknownProvider
	}
	ctx, cancel := context.WithTimeout(ctx, VerifyTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "integrations.verify", trace.WithAttributes()) // no account data in the span
	defer span.End()

	start := time.Now()
	err := prov.Verify(ctx, p.account)
	result := "ok"
	switch {
	case err == nil:
	case errors.Is(err, domain.ErrRejected):
		result, err = "rejected", domain.ErrRejected
	default:
		result, err = "unavailable", domain.ErrUnavailable
	}
	observeVerify(ctx, p.provider, result, time.Since(start))
	return err
}
