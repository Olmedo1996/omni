package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/integrations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/integrations/app"
	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

// HealthRepo is the persistence of spec 0023 (health of connections, token rotation and
// re-encryption).
type HealthRepo struct{}

var _ app.HealthRepository = HealthRepo{}

// TenantIDs implements app.HealthRepository.
func (HealthRepo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	return run(ctx, "list companies", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.ListTenantIDs(ctx)
	})
}

func decodeReasons(raw []byte) ([]domain.Reason, error) {
	var out []domain.Reason
	if len(raw) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("integrations: damaged health reasons")
	}
	return out, nil
}

func decodeDetails(raw []byte) (map[string]string, error) {
	out := map[string]string{}
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("integrations: damaged health details")
	}
	return out, nil
}

// ClaimCheck implements app.HealthRepository.
func (HealthRepo) ClaimCheck(ctx context.Context, tenant, id uuid.UUID, now, staleBefore time.Time) (app.HealthRow, bool, error) {
	r, err := run(ctx, "claim health check", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.ClaimHealthCheckRow, error) {
		return q.ClaimHealthCheck(ctx, sqlcgen.ClaimHealthCheckParams{ConnectionID: id, TenantID: tenant, Now: now, StaleBefore: staleBefore})
	})
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return app.HealthRow{}, false, nil
	case err != nil:
		return app.HealthRow{}, false, err
	case r.CheckStartedAt == nil:
		return app.HealthRow{}, false, errors.New("integrations: a health claim without its time")
	}
	reasons, err := decodeReasons(r.Reasons)
	if err != nil {
		return app.HealthRow{}, false, err
	}
	row := app.HealthRow{
		State: domain.HealthState(r.State), Reasons: reasons, CheckedAt: r.CheckedAt, Claimed: *r.CheckStartedAt,
		NextCheckAt: r.NextCheckAt, UnknownStreak: int(r.UnknownStreak), AlertedProblem: r.AlertedProblem,
	}
	if r.NotifiedState != nil {
		row.Notified = domain.HealthState(*r.NotifiedState)
	}
	if r.CheckedAt != nil {
		var rep domain.HealthReport
		if err := json.Unmarshal(r.ProviderFlags, &rep); err != nil {
			return app.HealthRow{}, false, errors.New("integrations: damaged health flags")
		}
		if rep.Details, err = decodeDetails(r.Provider); err != nil {
			return app.HealthRow{}, false, err
		}
		row.Report = &rep
	}
	return row, true, nil
}

// SaveHealth implements app.HealthRepository.
func (HealthRepo) SaveHealth(ctx context.Context, h app.HealthSave) (saved, again bool, err error) {
	reasons := h.Reasons
	if reasons == nil {
		reasons = []domain.Reason{}
	}
	rs, err := json.Marshal(reasons)
	if err != nil {
		return false, false, errors.New("integrations: cannot encode health reasons")
	}
	flags, details := []byte("{}"), []byte("{}")
	if h.Report != nil {
		if flags, err = json.Marshal(h.Report); err != nil {
			return false, false, errors.New("integrations: cannot encode health flags")
		}
		if len(h.Report.Details) > 0 {
			if details, err = json.Marshal(h.Report.Details); err != nil {
				return false, false, errors.New("integrations: cannot encode health details")
			}
		}
	}
	var notified *string
	if h.Notified != "" {
		notified = ptr(string(h.Notified))
	}
	again, err = run(ctx, "save health", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		return q.SaveHealth(ctx, sqlcgen.SaveHealthParams{
			State: string(h.State), Reasons: rs, Provider: details, ProviderFlags: flags, CheckedAt: h.CheckedAt,
			Now: h.Now, NextCheckAt: h.NextCheckAt, ReadNextCheckAt: h.ReadNextCheckAt, UnknownStreak: int16(min(h.UnknownStreak, 1000)), //nolint:gosec // capped
			NotifiedState: notified, AlertedProblem: h.AlertedProblem,
			TenantID: h.TenantID, ConnectionID: h.ConnectionID, Claimed: h.Claimed,
		})
	})
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return false, false, nil
	case err != nil:
		return false, false, err
	}
	return true, again, nil
}

// ReleaseClaim implements app.HealthRepository.
func (HealthRepo) ReleaseClaim(ctx context.Context, tenant, id uuid.UUID, claimed time.Time) error {
	_, err := run(ctx, "release health claim", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.ReleaseHealthClaim(ctx, sqlcgen.ReleaseHealthClaimParams{TenantID: tenant, ConnectionID: id, Claimed: claimed})
	})
	return err
}

// GetHealth implements app.HealthRepository.
func (HealthRepo) GetHealth(ctx context.Context, tenant, id uuid.UUID) (app.StoredHealth, error) {
	r, err := run(ctx, "get health", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.GetHealthRow, error) {
		return q.GetHealth(ctx, sqlcgen.GetHealthParams{TenantID: tenant, ConnectionID: id})
	})
	if err != nil {
		return app.StoredHealth{}, err
	}
	reasons, err := decodeReasons(r.Reasons)
	if err != nil {
		return app.StoredHealth{}, err
	}
	details, err := decodeDetails(r.Provider)
	if err != nil {
		return app.StoredHealth{}, err
	}
	next := r.NextCheckAt
	return app.StoredHealth{
		State: domain.HealthState(r.State), Reasons: reasons, Details: details, CheckedAt: r.CheckedAt,
		EvaluatedAt: r.EvaluatedAt, NextCheckAt: &next, CheckRequestedAt: r.CheckRequestedAt,
		Checking: r.CheckStartedAt != nil,
	}, nil
}

// HealthStates implements app.HealthRepository.
func (HealthRepo) HealthStates(ctx context.Context, tenant uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]domain.HealthState, error) {
	rows, err := run(ctx, "list health states", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.ListHealthStatesRow, error) {
		return q.ListHealthStates(ctx, sqlcgen.ListHealthStatesParams{TenantID: tenant, Ids: ids})
	})
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]domain.HealthState, len(rows))
	for _, r := range rows {
		out[r.ConnectionID] = domain.HealthState(r.State)
	}
	return out, nil
}

// RequestCheck implements app.HealthRepository.
func (HealthRepo) RequestCheck(ctx context.Context, tenant, id uuid.UUID, now, askedBefore time.Time) (bool, error) {
	n, err := run(ctx, "request health check", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.RequestHealthCheck(ctx, sqlcgen.RequestHealthCheckParams{ConnectionID: id, TenantID: tenant, Now: now, AskedBefore: askedBefore})
	})
	return n == 1, err
}

// QueueCheck implements app.HealthRepository.
func (HealthRepo) QueueCheck(ctx context.Context, tenant, id uuid.UUID, now time.Time) error {
	_, err := run(ctx, "queue health check", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.QueueHealthCheck(ctx, sqlcgen.QueueHealthCheckParams{ConnectionID: id, TenantID: tenant, Now: now})
	})
	return err
}

// DueConnections implements app.HealthRepository.
func (HealthRepo) DueConnections(ctx context.Context, tenant uuid.UUID, now, evaluatedBefore time.Time, limit int32) ([]uuid.UUID, error) {
	return run(ctx, "list due health checks", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.ListHealthDue(ctx, sqlcgen.ListHealthDueParams{TenantID: tenant, EvaluatedBefore: evaluatedBefore, Now: now, Lim: limit})
	})
}

// RotateWebhookToken implements app.HealthRepository.
func (HealthRepo) RotateWebhookToken(ctx context.Context, r app.Rotation) (bool, error) {
	n, err := run(ctx, "rotate webhook token", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.RotateWebhookToken(ctx, sqlcgen.RotateWebhookTokenParams{
			PrevUntil: r.PreviousUntil, NewHash: r.NewHash, WebhookTokenEnc: r.WebhookTokenEnc,
			CredentialsEnc: r.CredentialsEnc, KeyID: pgtype.Int2{Int16: r.KeyID, Valid: true}, Now: r.Now,
			TenantID: r.TenantID, ID: r.ID, CurrentHash: r.CurrentHash,
		})
	})
	return n == 1, err
}

// ClearPreviousToken implements app.HealthRepository.
func (HealthRepo) ClearPreviousToken(ctx context.Context, tenant, id uuid.UUID, now time.Time, all bool) (bool, error) {
	n, err := run(ctx, "clear previous token", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.ClearPreviousToken(ctx, sqlcgen.ClearPreviousTokenParams{Now: now, TenantID: tenant, ID: id, ClearAll: all})
	})
	return n == 1, err
}

// PreviousTokenUntil implements app.HealthRepository.
func (HealthRepo) PreviousTokenUntil(ctx context.Context, tenant, id uuid.UUID) (*time.Time, error) {
	return run(ctx, "get previous token", func(ctx context.Context, q *sqlcgen.Queries) (*time.Time, error) {
		return q.GetPreviousTokenUntil(ctx, sqlcgen.GetPreviousTokenUntilParams{TenantID: tenant, ID: id})
	})
}

// StaleKeyConnections implements app.HealthRepository.
func (HealthRepo) StaleKeyConnections(ctx context.Context, tenant uuid.UUID, current int16, limit int32) ([]app.StaleSealed, error) {
	rows, err := run(ctx, "list stale keys", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.ListStaleKeyConnectionsRow, error) {
		return q.ListStaleKeyConnections(ctx, sqlcgen.ListStaleKeyConnectionsParams{
			TenantID: tenant, CurrentKeyID: pgtype.Int2{Int16: current, Valid: true}, Lim: limit,
		})
	})
	if err != nil {
		return nil, err
	}
	out := make([]app.StaleSealed, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.StaleSealed{
			ID: r.ID, CredentialsEnc: r.CredentialsEnc, WebhookTokenEnc: r.WebhookTokenEnc,
			KeyID: r.KeyID.Int16, Version: r.CredentialsVersion,
		})
	}
	return out, nil
}

// Reseal implements app.HealthRepository.
func (HealthRepo) Reseal(ctx context.Context, r app.Reseal) (bool, error) {
	n, err := run(ctx, "reseal connection", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.ResealConnection(ctx, sqlcgen.ResealConnectionParams{
			CredentialsEnc: r.CredentialsEnc, WebhookTokenEnc: r.WebhookTokenEnc,
			KeyID: pgtype.Int2{Int16: r.KeyID, Valid: true}, Now: r.Now, TenantID: r.TenantID, ID: r.ID,
			OldKeyID: pgtype.Int2{Int16: r.OldKeyID, Valid: true}, Version: r.Version,
		})
	})
	return n == 1, err
}
