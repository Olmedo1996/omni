package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/ai/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
)

// ExternalRow is what is saved of an external action (spec 0064 §8).
type ExternalRow = domain.ExternalAction

func toExternal(r sqlcgen.AiAction) domain.ExternalAction {
	a := domain.ExternalAction{
		ID: r.ID, Name: r.Name, Description: r.Description, Method: r.Method, URL: r.Url,
		AuthKind: r.AuthKind, AuthHeader: r.AuthHeader, HasCredential: len(r.AuthSealed) > 0,
		Identity: r.Identity, Body: r.Body, Fields: r.Fields, Enabled: r.Enabled, Version: r.Version,
		LastCalledAt: r.LastCalledAt, LastStatus: r.LastStatus, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	_ = json.Unmarshal(r.Headers, &a.Headers)
	_ = json.Unmarshal(r.Params, &a.Params)
	if a.Headers == nil {
		a.Headers = []domain.Header{}
	}
	if a.Params == nil {
		a.Params = []domain.Param{}
	}
	if a.Fields == nil {
		a.Fields = []string{}
	}
	return a
}

func jsonOf(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return []byte("[]")
	}
	return b
}

func keyID(k *int16) pgtype.Int2 {
	if k == nil {
		return pgtype.Int2{}
	}
	return pgtype.Int2{Int16: *k, Valid: true}
}

func fieldsOrEmpty(f []string) []string {
	if f == nil {
		return []string{}
	}
	return f
}

// ListExternal implements app.ExternalRepository.
func (Repo) ListExternal(ctx context.Context, tenant uuid.UUID) ([]domain.ExternalAction, error) {
	return run(ctx, "list external actions", func(ctx context.Context, q *sqlcgen.Queries) ([]domain.ExternalAction, error) {
		rows, err := q.ListExternalActions(ctx, tenant)
		out := make([]domain.ExternalAction, len(rows))
		for i, r := range rows {
			out[i] = toExternal(r)
		}
		return out, err
	})
}

// CountExternal implements app.ExternalRepository.
func (Repo) CountExternal(ctx context.Context, tenant uuid.UUID) (int, error) {
	return run(ctx, "count external actions", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
		n, err := q.CountExternalActions(ctx, tenant)
		return int(n), err
	})
}

// GetExternal implements app.ExternalRepository.
func (Repo) GetExternal(ctx context.Context, tenant, id uuid.UUID) (domain.ExternalAction, domain.ExternalSealed, error) {
	type pair struct {
		a domain.ExternalAction
		s domain.ExternalSealed
	}
	p, err := run(ctx, "get external action", func(ctx context.Context, q *sqlcgen.Queries) (pair, error) {
		r, err := q.GetExternalAction(ctx, sqlcgen.GetExternalActionParams{TenantID: tenant, ID: id})
		if err != nil {
			return pair{}, err
		}
		s := domain.ExternalSealed{Auth: r.AuthSealed, Secret: r.SecretSealed, SecretKey: r.SecretKeyID}
		if r.AuthKeyID.Valid {
			k := r.AuthKeyID.Int16
			s.AuthKeyID = &k
		}
		return pair{toExternal(r), s}, nil
	})
	return p.a, p.s, err
}

// InsertExternal implements app.ExternalRepository.
func (Repo) InsertExternal(ctx context.Context, tenant uuid.UUID, a domain.ExternalAction, s domain.ExternalSealed, by uuid.UUID, now time.Time) (domain.ExternalAction, error) {
	return run(ctx, "insert external action", func(ctx context.Context, q *sqlcgen.Queries) (domain.ExternalAction, error) {
		r, err := q.InsertExternalAction(ctx, sqlcgen.InsertExternalActionParams{
			ID: a.ID, TenantID: tenant, Name: a.Name, Description: a.Description, Method: a.Method, Url: a.URL,
			AuthKind: a.AuthKind, AuthHeader: a.AuthHeader, AuthSealed: s.Auth, AuthKeyID: keyID(s.AuthKeyID),
			Headers: jsonOf(a.Headers), Params: jsonOf(a.Params), Identity: a.Identity, Body: a.Body,
			Fields: fieldsOrEmpty(a.Fields), SecretSealed: s.Secret, SecretKeyID: s.SecretKey, Enabled: a.Enabled,
			By: &by, Now: now,
		})
		return toExternal(r), err
	})
}

// UpdateExternal implements app.ExternalRepository: at the version read (domain.ErrVersion);
// keep leaves the sealed credential as it is.
func (Repo) UpdateExternal(ctx context.Context, tenant uuid.UUID, a domain.ExternalAction, version int32, keep bool, s domain.ExternalSealed, by uuid.UUID, now time.Time) (domain.ExternalAction, error) {
	out, err := run(ctx, "update external action", func(ctx context.Context, q *sqlcgen.Queries) (domain.ExternalAction, error) {
		r, err := q.UpdateExternalAction(ctx, sqlcgen.UpdateExternalActionParams{
			Name: a.Name, Description: a.Description, Method: a.Method, Url: a.URL, AuthKind: a.AuthKind, AuthHeader: a.AuthHeader,
			KeepCredential: keep, AuthSealed: s.Auth, AuthKeyID: keyID(s.AuthKeyID),
			Headers: jsonOf(a.Headers), Params: jsonOf(a.Params), Identity: a.Identity, Body: a.Body,
			Fields: fieldsOrEmpty(a.Fields), Enabled: a.Enabled, By: &by, Now: now,
			TenantID: tenant, ID: a.ID, ExpectedVersion: version,
		})
		return toExternal(r), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ExternalAction{}, domain.ErrVersion
	}
	return out, err
}

// RotateExternalSecret implements app.ExternalRepository.
func (Repo) RotateExternalSecret(ctx context.Context, tenant, id uuid.UUID, sealed []byte, key int16, by uuid.UUID, now time.Time) (domain.ExternalAction, error) {
	return run(ctx, "rotate external secret", func(ctx context.Context, q *sqlcgen.Queries) (domain.ExternalAction, error) {
		r, err := q.RotateExternalSecret(ctx, sqlcgen.RotateExternalSecretParams{
			SecretSealed: sealed, SecretKeyID: key, By: &by, Now: now, TenantID: tenant, ID: id,
		})
		return toExternal(r), err
	})
}

// DeleteExternal implements app.ExternalRepository.
func (Repo) DeleteExternal(ctx context.Context, tenant, id uuid.UUID) (bool, error) {
	return run(ctx, "delete external action", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.DeleteExternalAction(ctx, sqlcgen.DeleteExternalActionParams{TenantID: tenant, ID: id})
		return n > 0, err
	})
}

// TouchExternal implements app.ExternalRepository: when it was last called and how it went.
func (Repo) TouchExternal(ctx context.Context, tenant, id uuid.UUID, status string, now time.Time) error {
	_, err := run(ctx, "touch external action", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.TouchExternalAction(ctx, sqlcgen.TouchExternalActionParams{Now: &now, Status: status, TenantID: tenant, ID: id})
	})
	return err
}

func toConfirmation(r sqlcgen.AiActionConfirmation) domain.Confirmation {
	c := domain.Confirmation{ID: r.ID, ConversationID: r.ConversationID, ActionID: r.ActionID, AskedSeq: r.AskedSeq, State: r.State, CreatedAt: r.CreatedAt}
	_ = json.Unmarshal(r.Input, &c.Input)
	return c
}

// PendingConfirmation implements app.ExternalRepository: domain.ErrNotFound when none waits.
func (Repo) PendingConfirmation(ctx context.Context, tenant, conversation uuid.UUID) (domain.Confirmation, error) {
	return run(ctx, "pending confirmation", func(ctx context.Context, q *sqlcgen.Queries) (domain.Confirmation, error) {
		r, err := q.PendingConfirmation(ctx, sqlcgen.PendingConfirmationParams{TenantID: tenant, ConversationID: conversation})
		return toConfirmation(r), err
	})
}

// AskConfirmation implements app.ExternalRepository: an older waiting question is cancelled.
func (Repo) AskConfirmation(ctx context.Context, tenant uuid.UUID, c domain.Confirmation, now time.Time) error {
	_, err := run(ctx, "ask confirmation", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		if err := q.CancelConfirmations(ctx, sqlcgen.CancelConfirmationsParams{Now: &now, TenantID: tenant, ConversationID: c.ConversationID}); err != nil {
			return struct{}{}, err
		}
		in, err := json.Marshal(c.Input)
		if err != nil || string(in) == "null" {
			in = []byte("{}")
		}
		_, err = q.InsertConfirmation(ctx, sqlcgen.InsertConfirmationParams{
			ID: c.ID, TenantID: tenant, ConversationID: c.ConversationID, ActionID: c.ActionID, Input: in, AskedSeq: c.AskedSeq, Now: now,
		})
		return struct{}{}, err
	})
	return err
}

// DecideConfirmation implements app.ExternalRepository: domain.ErrNotFound when it no longer
// waits (another job decided it).
func (Repo) DecideConfirmation(ctx context.Context, tenant, id uuid.UUID, state string, now time.Time) error {
	_, err := run(ctx, "decide confirmation", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		_, err := q.DecideConfirmation(ctx, sqlcgen.DecideConfirmationParams{State: state, Now: &now, TenantID: tenant, ID: id})
		return struct{}{}, err
	})
	return err
}
