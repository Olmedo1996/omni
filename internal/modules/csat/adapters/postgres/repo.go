// Package postgres implements the persistence of satisfaction surveys with sqlc. Every method
// runs in the transaction of the context (tx.From), whose company comes from the context, so
// row level security applies on top of the company each query names.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/csat/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/csat/app"
	"github.com/Olmedo1996/omni/internal/modules/csat/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds each query.
const QueryTimeout = 5 * time.Second

const foreignKeyViolation = "23503"

// Repo is the repository of the module.
type Repo struct{}

var _ app.Repository = Repo{}

func q(ctx context.Context) (context.Context, context.CancelFunc, *sqlcgen.Queries, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return ctx, func() {}, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	return ctx, cancel, sqlcgen.New(t), nil
}

func wrap(what string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return fmt.Errorf("csat: %s: %w", what, err)
}

func tenant(ctx context.Context) (uuid.UUID, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return uuid.Nil, ptenancy.ErrNoTenant
	}
	return t, nil
}

func toSettings(r sqlcgen.InboxCsatSetting) domain.Settings {
	tags := r.Tags
	if tags == nil {
		tags = []string{}
	}
	return domain.Settings{InboxID: r.InboxID, Enabled: r.Enabled, Message: r.Message, WindowDays: int(r.WindowDays),
		TagRule: domain.TagRule(r.TagRule), Tags: tags, Version: r.Version, UpdatedAt: r.UpdatedAt}
}

// Settings implements app.Repository.
func (Repo) Settings(ctx context.Context, inbox uuid.UUID) (domain.Settings, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Settings{}, err
	}
	r, err := qs.Settings(ctx, inbox)
	if err != nil {
		return domain.Settings{}, wrap("settings", err)
	}
	return toSettings(r), nil
}

// SaveSettings implements app.Repository.
func (Repo) SaveSettings(ctx context.Context, s domain.Settings, by uuid.UUID, now time.Time) (domain.Settings, error) {
	t, err := tenant(ctx)
	if err != nil {
		return domain.Settings{}, err
	}
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Settings{}, err
	}
	var row sqlcgen.InboxCsatSetting
	if s.Version == 0 {
		row, err = qs.InsertSettings(ctx, sqlcgen.InsertSettingsParams{TenantID: t, InboxID: s.InboxID, Enabled: s.Enabled,
			Message: s.Message, WindowDays: int32(s.WindowDays), //nolint:gosec // 1 to 90, checked by the domain
			TagRule: string(s.TagRule), Tags: s.Tags, UpdatedBy: &by, UpdatedAt: now})
	} else {
		row, err = qs.UpdateSettings(ctx, sqlcgen.UpdateSettingsParams{InboxID: s.InboxID, Enabled: s.Enabled,
			Message: s.Message, WindowDays: int32(s.WindowDays), //nolint:gosec // 1 to 90, checked by the domain
			TagRule: string(s.TagRule), Tags: s.Tags, UpdatedBy: &by,
			UpdatedAt: now, Version: s.Version})
	}
	var pe *pgconn.PgError
	switch {
	case errors.As(err, &pe) && pe.Code == foreignKeyViolation:
		return domain.Settings{}, domain.ErrNotFound // not an inbox of the company
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Settings{}, domain.ErrVersionConflict
	case err != nil:
		return domain.Settings{}, wrap("save settings", err)
	}
	return toSettings(row), nil
}

// AnyEnabled implements app.Repository.
func (Repo) AnyEnabled(ctx context.Context) (bool, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	ok, err := qs.AnyEnabled(ctx)
	if err != nil {
		return false, wrap("any enabled", err)
	}
	return ok, nil
}

// Resolution implements app.Repository.
func (Repo) Resolution(ctx context.Context, conversation uuid.UUID) (domain.Resolution, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Resolution{}, err
	}
	r, err := qs.Resolution(ctx, conversation)
	if err != nil {
		return domain.Resolution{}, wrap("resolution", err)
	}
	out := domain.Resolution{ConversationID: r.ID, InboxID: r.InboxID, TeamID: r.TeamID, AssigneeID: r.AssigneeID,
		Resolved: r.Status == "resolved", CycleStartedAt: r.CycleStartedAt, CycleRepliedAt: r.CycleRepliedAt, Tags: r.Tags}
	if !r.LastSurveyAt.Equal(time.Unix(0, 0)) {
		at := r.LastSurveyAt
		out.LastSurveyAt = &at
	}
	return out, nil
}

// InsertSurvey implements app.Repository.
func (Repo) InsertSurvey(ctx context.Context, s app.NewSurvey) (bool, error) {
	t, err := tenant(ctx)
	if err != nil {
		return false, err
	}
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	_, err = qs.InsertSurvey(ctx, sqlcgen.InsertSurveyParams{ID: s.ID, TenantID: t, ConversationID: s.ConversationID,
		CycleStartedAt: s.CycleStartedAt, InboxID: s.InboxID, TeamID: s.TeamID, AssigneeID: s.AssigneeID,
		TokenHash: s.TokenHash, SentAt: s.SentAt, ExpiresAt: s.ExpiresAt})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, wrap("insert survey", err)
	}
	return true, nil
}

// DeleteSurvey implements app.Repository.
func (Repo) DeleteSurvey(ctx context.Context, id uuid.UUID) error {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	return wrapNil("delete survey", qs.DeleteSurvey(ctx, id))
}

func wrapNil(what string, err error) error {
	if err == nil {
		return nil
	}
	return wrap(what, err)
}

type surveyRow struct {
	ID, ConversationID, InboxID    uuid.UUID
	TeamID, AssigneeID, MessageID  *uuid.UUID
	SentAt, ExpiresAt              time.Time
	Rating                         pgtype.Int2
	Comment                        *string
	RespondedAt, ResponseUpdatedAt *time.Time
}

func (r surveyRow) survey() domain.Survey {
	s := domain.Survey{ID: r.ID, ConversationID: r.ConversationID, InboxID: r.InboxID, TeamID: r.TeamID,
		AssigneeID: r.AssigneeID, MessageID: r.MessageID, SentAt: r.SentAt, ExpiresAt: r.ExpiresAt}
	if r.Rating.Valid && r.RespondedAt != nil && r.ResponseUpdatedAt != nil {
		c := ""
		if r.Comment != nil {
			c = *r.Comment
		}
		s.Response = &domain.Response{Rating: int(r.Rating.Int16), Comment: c, CreatedAt: *r.RespondedAt, UpdatedAt: *r.ResponseUpdatedAt}
	}
	return s
}

// SurveyByToken implements app.Repository.
func (Repo) SurveyByToken(ctx context.Context, hash []byte) (domain.Survey, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Survey{}, err
	}
	r, err := qs.SurveyByToken(ctx, hash)
	if err != nil {
		return domain.Survey{}, wrap("survey by token", err)
	}
	return surveyRow(r).survey(), nil
}

// SurveyByID implements app.Repository.
func (Repo) SurveyByID(ctx context.Context, id uuid.UUID) (domain.Survey, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Survey{}, err
	}
	r, err := qs.SurveyByID(ctx, id)
	if err != nil {
		return domain.Survey{}, wrap("survey", err)
	}
	return surveyRow(r).survey(), nil
}

// ConversationSurveys implements app.Repository.
func (Repo) ConversationSurveys(ctx context.Context, conversation uuid.UUID) ([]domain.Survey, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.ConversationSurveys(ctx, conversation)
	if err != nil {
		return nil, wrap("conversation surveys", err)
	}
	out := make([]domain.Survey, len(rows))
	for i, r := range rows {
		out[i] = surveyRow(r).survey()
	}
	return out, nil
}

// Answer implements app.Repository.
func (Repo) Answer(ctx context.Context, survey uuid.UUID, a domain.Answer, now time.Time) (domain.Response, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Response{}, err
	}
	r, err := qs.Answer(ctx, sqlcgen.AnswerParams{Rating: int16(a.Rating), //nolint:gosec // 1 to 5, checked by the domain
		Comment: a.Comment, Now: now, SurveyID: survey})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Response{}, domain.ErrClosed
	}
	if err != nil {
		return domain.Response{}, wrap("answer", err)
	}
	return domain.Response{Rating: int(r.Rating), Comment: r.Comment, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}, nil
}

// TenantName implements app.Repository.
func (Repo) TenantName(ctx context.Context, t uuid.UUID) (string, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return "", err
	}
	n, err := qs.TenantName(ctx, t)
	if err != nil {
		return "", wrap("tenant name", err)
	}
	return n, nil
}

func ids(v []uuid.UUID) []uuid.UUID {
	if v == nil {
		return []uuid.UUID{}
	}
	return v
}

// Figures implements app.Repository.
func (Repo) Figures(ctx context.Context, f app.Filter) (domain.Figures, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Figures{}, err
	}
	sent, err := qs.ReportSent(ctx, sqlcgen.ReportSentParams{Since: f.Since, Until: f.Until,
		InboxIds: ids(f.Inboxes), TeamIds: ids(f.Teams), AgentIds: ids(f.Agents)})
	if err != nil {
		return domain.Figures{}, wrap("report sent", err)
	}
	rows, err := qs.ReportRatings(ctx, sqlcgen.ReportRatingsParams{Since: f.Since, Until: f.Until,
		InboxIds: ids(f.Inboxes), TeamIds: ids(f.Teams), AgentIds: ids(f.Agents)})
	if err != nil {
		return domain.Figures{}, wrap("report ratings", err)
	}
	out := domain.Figures{Sent: sent}
	for _, r := range rows {
		if r.Rating < 1 || r.Rating > 5 {
			continue
		}
		out.ByRating[r.Rating-1] = r.N
		out.Responses += r.N
		if domain.Satisfied(int(r.Rating)) {
			out.Satisfied += r.N
		}
	}
	return out, nil
}

// Responses implements app.Repository.
func (Repo) Responses(ctx context.Context, f app.Filter, after *app.Cursor, limit int) ([]app.ResponseLine, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	ratings := make([]int16, 0, len(f.Ratings))
	for _, r := range f.Ratings {
		ratings = append(ratings, int16(r)) //nolint:gosec // 1 to 5, checked by the handler
	}
	p := sqlcgen.ReportResponsesParams{Since: f.Since, Until: f.Until, InboxIds: ids(f.Inboxes), TeamIds: ids(f.Teams),
		AgentIds: ids(f.Agents), Ratings: ratings, Lim: int32(limit)} //nolint:gosec // at most 1000, checked by the app
	if after != nil {
		at := after.SentAt
		p.AfterSent, p.AfterID = &at, after.ID
	}
	rows, err := qs.ReportResponses(ctx, p)
	if err != nil {
		return nil, wrap("report responses", err)
	}
	out := make([]app.ResponseLine, len(rows))
	for i, r := range rows {
		out[i] = app.ResponseLine{SurveyID: r.ID, ConversationID: r.ConversationID, Number: r.Number, ContactName: r.ContactName,
			InboxID: r.InboxID, TeamID: r.TeamID, AssigneeID: r.AssigneeID, SentAt: r.SentAt, Rating: int(r.Rating),
			Comment: r.Comment, RespondedAt: r.RespondedAt}
	}
	return out, nil
}

// PurgeUnanswered implements app.Repository.
func (Repo) PurgeUnanswered(ctx context.Context, before time.Time) (int64, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	n, err := qs.PurgeUnanswered(ctx, before)
	if err != nil {
		return 0, wrap("purge", err)
	}
	return n, nil
}

// TenantIDs implements app.Repository.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	out, err := qs.TenantsWithSurveys(ctx)
	if err != nil {
		return nil, wrap("tenants", err)
	}
	return out, nil
}

// TenantLocale implements app.Repository.
func (Repo) TenantLocale(ctx context.Context, t uuid.UUID) (string, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return "", err
	}
	l, err := qs.TenantLocale(ctx, t)
	if err != nil {
		return "", wrap("tenant locale", err)
	}
	return l, nil
}

// TenantTimeZone implements app.Repository.
func (Repo) TenantTimeZone(ctx context.Context, t uuid.UUID) (string, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return "", err
	}
	z, err := qs.TenantTimeZone(ctx, t)
	if err != nil {
		return "", wrap("tenant time zone", err)
	}
	return z, nil
}

// InboxExists implements app.Repository.
func (Repo) InboxExists(ctx context.Context, inbox uuid.UUID) (bool, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	ok, err := qs.InboxExists(ctx, inbox)
	if err != nil {
		return false, wrap("inbox exists", err)
	}
	return ok, nil
}
