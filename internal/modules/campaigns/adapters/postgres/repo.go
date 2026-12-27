// Package postgres implements the persistence of campaigns with sqlc. Every method runs in
// the transaction of the context (tx.From), whose company comes from the context, so row
// level security applies on top of the company each query names.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/campaigns/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/campaigns/app"
	"github.com/Olmedo1996/omni/internal/modules/campaigns/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds each query; freezing an audience runs many short ones.
const QueryTimeout = 10 * time.Second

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
	return fmt.Errorf("campaigns: %s: %w", what, err)
}

func tenant(ctx context.Context) (uuid.UUID, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return uuid.Nil, ptenancy.ErrNoTenant
	}
	return t, nil
}

// prep opens the queries and reads the company of ctx.
func prep(ctx context.Context) (context.Context, context.CancelFunc, *sqlcgen.Queries, uuid.UUID, error) {
	ctx, cancel, qs, err := q(ctx)
	if err != nil {
		return ctx, cancel, nil, uuid.Nil, err
	}
	t, err := tenant(ctx)
	return ctx, cancel, qs, t, err
}

func toCampaign(r sqlcgen.Campaign) (domain.Campaign, error) {
	vars := map[string]domain.Variable{}
	if len(r.Variables) > 0 {
		if err := json.Unmarshal(r.Variables, &vars); err != nil {
			return domain.Campaign{}, fmt.Errorf("campaigns: variables: %w", err)
		}
	}
	return domain.Campaign{
		ID: r.ID, TenantID: r.TenantID, Name: r.Name, InboxID: r.InboxID, Channel: domain.Channel(r.Channel),
		TemplateName: r.TemplateName, TemplateLang: r.TemplateLang, EmailSubject: r.EmailSubject, EmailBody: r.EmailBody, Variables: vars, AudienceFilter: string(r.AudienceFilter),
		AudienceViewID: r.AudienceViewID, ConsentMode: domain.ConsentMode(r.ConsentMode), RatePerMinute: int(r.RatePerMinute),
		Status: domain.Status(r.Status), ScheduledAt: r.ScheduledAt, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt,
		NextBatchAt: r.NextBatchAt, PauseReason: r.PauseReason, FailuresInRow: int(r.FailuresInRow), CreatedBy: r.CreatedBy,
		Version: int(r.Version), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}, nil
}

func varsJSON(v map[string]domain.Variable) ([]byte, error) {
	if v == nil {
		v = map[string]domain.Variable{}
	}
	return json.Marshal(v)
}

// Insert implements app.Repository.
func (Repo) Insert(ctx context.Context, c domain.Campaign) (domain.Campaign, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Campaign{}, err
	}
	vars, err := varsJSON(c.Variables)
	if err != nil {
		return domain.Campaign{}, err
	}
	r, err := qs.InsertCampaign(ctx, sqlcgen.InsertCampaignParams{
		ID: c.ID, TenantID: t, Name: c.Name, InboxID: c.InboxID, Channel: string(c.Channel), TemplateName: c.TemplateName,
		TemplateLang: c.TemplateLang, EmailSubject: c.EmailSubject, EmailBody: c.EmailBody, Variables: vars, AudienceFilter: []byte(c.AudienceFilter), AudienceViewID: c.AudienceViewID,
		ConsentMode: string(c.ConsentMode), RatePerMinute: int32(c.RatePerMinute), CreatedBy: c.CreatedBy, Now: c.CreatedAt, //nolint:gosec // rate is validated to 1..600
	})
	if err != nil {
		return domain.Campaign{}, wrap("insert", err)
	}
	return toCampaign(r)
}

// Get implements app.Repository.
func (Repo) Get(ctx context.Context, id uuid.UUID) (domain.Campaign, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Campaign{}, err
	}
	r, err := qs.GetCampaign(ctx, sqlcgen.GetCampaignParams{TenantID: t, ID: id})
	if err != nil {
		return domain.Campaign{}, wrap("get", err)
	}
	return toCampaign(r)
}

// Lock implements app.Repository.
func (Repo) Lock(ctx context.Context, id uuid.UUID) (domain.Campaign, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Campaign{}, err
	}
	r, err := qs.LockCampaign(ctx, sqlcgen.LockCampaignParams{TenantID: t, ID: id})
	if err != nil {
		return domain.Campaign{}, wrap("lock", err)
	}
	return toCampaign(r)
}

// List implements app.Repository.
func (Repo) List(ctx context.Context, after *app.Cursor, limit int) ([]domain.Campaign, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	p := sqlcgen.ListCampaignsParams{TenantID: t, Lim: int32(limit)} //nolint:gosec // limit is bounded by the caller
	if after != nil {
		p.HasAfter, p.AfterAt, p.AfterID = true, after.CreatedAt, after.ID
	}
	rows, err := qs.ListCampaigns(ctx, p)
	if err != nil {
		return nil, wrap("list", err)
	}
	out := make([]domain.Campaign, 0, len(rows))
	for _, r := range rows {
		c, err := toCampaign(r)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// UpdateDraft implements app.Repository.
func (Repo) UpdateDraft(ctx context.Context, id uuid.UUID, d domain.Draft, version int, now time.Time) (domain.Campaign, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Campaign{}, err
	}
	vars, err := varsJSON(d.Variables)
	if err != nil {
		return domain.Campaign{}, err
	}
	r, err := qs.UpdateDraft(ctx, sqlcgen.UpdateDraftParams{
		Name: d.Name, InboxID: d.InboxID, Channel: string(d.Channel), TemplateName: d.TemplateName, TemplateLang: d.TemplateLang,
		EmailSubject: d.EmailSubject, EmailBody: d.EmailBody, Variables: vars,
		AudienceFilter: []byte(d.AudienceFilter), AudienceViewID: d.AudienceViewID, ConsentMode: string(d.ConsentMode),
		RatePerMinute: int32(d.RatePerMinute), Now: now, TenantID: t, ID: id, ExpectedVersion: int32(version), //nolint:gosec // rate is validated to 1..600, version is small
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Campaign{}, domain.ErrVersionConflict
	}
	if err != nil {
		return domain.Campaign{}, wrap("update", err)
	}
	return toCampaign(r)
}

// DeleteDraft implements app.Repository.
func (Repo) DeleteDraft(ctx context.Context, id uuid.UUID, version int) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	n, err := qs.DeleteDraft(ctx, sqlcgen.DeleteDraftParams{TenantID: t, ID: id, ExpectedVersion: int32(version)}) //nolint:gosec // bounded: small versions, rates and page sizes
	if err != nil {
		return false, wrap("delete", err)
	}
	return n > 0, nil
}

// SetStatus implements app.Repository.
func (Repo) SetStatus(ctx context.Context, c domain.Campaign, version int, now time.Time) (domain.Campaign, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Campaign{}, err
	}
	r, err := qs.SetCampaignStatus(ctx, sqlcgen.SetCampaignStatusParams{
		Status: string(c.Status), ScheduledAt: c.ScheduledAt, PauseReason: c.PauseReason, NextBatchAt: c.NextBatchAt,
		FinishedAt: c.FinishedAt, Now: now, TenantID: t, ID: c.ID, ExpectedVersion: int32(version), //nolint:gosec // bounded: small versions, rates and page sizes
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Campaign{}, domain.ErrVersionConflict
	}
	if err != nil {
		return domain.Campaign{}, wrap("status", err)
	}
	return toCampaign(r)
}

// Start implements app.Repository.
func (Repo) Start(ctx context.Context, id uuid.UUID, now time.Time) (domain.Campaign, bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Campaign{}, false, err
	}
	r, err := qs.StartCampaign(ctx, sqlcgen.StartCampaignParams{Now: now, TenantID: t, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Campaign{}, false, nil
	}
	if err != nil {
		return domain.Campaign{}, false, wrap("start", err)
	}
	c, err := toCampaign(r)
	return c, err == nil, err
}

// SetNextBatch implements app.Repository.
func (Repo) SetNextBatch(ctx context.Context, id uuid.UUID, at, now time.Time) error {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	if err := qs.SetNextBatch(ctx, sqlcgen.SetNextBatchParams{NextBatchAt: at, Now: now, TenantID: t, ID: id}); err != nil {
		return wrap("next batch", err)
	}
	return nil
}

// Complete implements app.Repository.
func (Repo) Complete(ctx context.Context, id uuid.UUID, now time.Time) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	n, err := qs.CompleteCampaign(ctx, sqlcgen.CompleteCampaignParams{Now: now, TenantID: t, ID: id})
	if err != nil {
		return false, wrap("complete", err)
	}
	return n > 0, nil
}

// AutoPause implements app.Repository.
func (Repo) AutoPause(ctx context.Context, id uuid.UUID, reason string, now time.Time) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	n, err := qs.AutoPause(ctx, sqlcgen.AutoPauseParams{PauseReason: &reason, Now: now, TenantID: t, ID: id})
	if err != nil {
		return false, wrap("pause", err)
	}
	return n > 0, nil
}

// AddFailure implements app.Repository.
func (Repo) AddFailure(ctx context.Context, id uuid.UUID, now time.Time) (int, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	n, err := qs.AddFailure(ctx, sqlcgen.AddFailureParams{Now: now, TenantID: t, ID: id})
	if err != nil {
		return 0, wrap("failure", err)
	}
	return int(n), nil
}

// ResetFailures implements app.Repository.
func (Repo) ResetFailures(ctx context.Context, id uuid.UUID) error {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	if err := qs.ResetFailures(ctx, sqlcgen.ResetFailuresParams{TenantID: t, ID: id}); err != nil {
		return wrap("reset failures", err)
	}
	return nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// InsertRecipient implements app.Repository.
func (Repo) InsertRecipient(ctx context.Context, r app.NewRecipient, now time.Time) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	n, err := qs.InsertRecipient(ctx, sqlcgen.InsertRecipientParams{ID: r.ID, TenantID: t, CampaignID: r.CampaignID,
		ContactID: r.ContactID, Status: r.Status, Reason: optional(r.Reason), Now: now})
	if err != nil {
		return false, wrap("insert recipient", err)
	}
	return n > 0, nil
}

// TakePending implements app.Repository.
func (Repo) TakePending(ctx context.Context, campaign uuid.UUID, limit int, now time.Time) ([]app.Taken, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.TakePending(ctx, sqlcgen.TakePendingParams{Now: now, TenantID: t, CampaignID: campaign, Lim: int32(limit)}) //nolint:gosec // bounded: small versions, rates and page sizes
	if err != nil {
		return nil, wrap("take", err)
	}
	out := make([]app.Taken, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.Taken{ID: r.ID, ContactID: r.ContactID})
	}
	return out, nil
}

// LockRecipient implements app.Repository.
func (Repo) LockRecipient(ctx context.Context, id uuid.UUID) (app.Recipient, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return app.Recipient{}, err
	}
	r, err := qs.LockRecipient(ctx, sqlcgen.LockRecipientParams{TenantID: t, ID: id})
	if err != nil {
		return app.Recipient{}, wrap("lock recipient", err)
	}
	return app.Recipient{ID: r.ID, CampaignID: r.CampaignID, ContactID: r.ContactID, Status: r.Status, Reason: r.Reason,
		ConversationID: r.ConversationID, MessageID: r.MessageID, SentAt: r.SentAt}, nil
}

// FinishRecipient implements app.Repository.
func (Repo) FinishRecipient(ctx context.Context, f app.Finish, now time.Time) error {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	if err := qs.FinishRecipient(ctx, sqlcgen.FinishRecipientParams{Status: f.Status, Reason: optional(f.Reason),
		ConversationID: f.ConversationID, MessageID: f.MessageID, SentAt: f.SentAt, Now: now, TenantID: t, ID: f.ID}); err != nil {
		return wrap("finish recipient", err)
	}
	return nil
}

// SkipPending implements app.Repository.
func (Repo) SkipPending(ctx context.Context, campaign uuid.UUID, reason string, now time.Time) (int64, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	n, err := qs.SkipPending(ctx, sqlcgen.SkipPendingParams{Reason: &reason, Now: now, TenantID: t, CampaignID: campaign})
	if err != nil {
		return 0, wrap("skip pending", err)
	}
	return n, nil
}

// FailStaleSending implements app.Repository.
func (Repo) FailStaleSending(ctx context.Context, campaign uuid.UUID, before, now time.Time) (int64, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	n, err := qs.FailStaleSending(ctx, sqlcgen.FailStaleSendingParams{Now: now, TenantID: t, CampaignID: campaign, Before: before})
	if err != nil {
		return 0, wrap("stale sending", err)
	}
	return n, nil
}

// CountOpen implements app.Repository.
func (Repo) CountOpen(ctx context.Context, campaign uuid.UUID) (int, int, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return 0, 0, err
	}
	r, err := qs.CountOpen(ctx, sqlcgen.CountOpenParams{TenantID: t, CampaignID: campaign})
	if err != nil {
		return 0, 0, wrap("count open", err)
	}
	return int(r.Pending), int(r.Sending), nil
}

// Report implements app.Repository.
func (Repo) Report(ctx context.Context, campaign uuid.UUID) (domain.Report, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Report{}, err
	}
	r, err := qs.CampaignReport(ctx, sqlcgen.CampaignReportParams{TenantID: t, CampaignID: campaign})
	if err != nil {
		return domain.Report{}, wrap("report", err)
	}
	reasons, err := qs.SkipReasons(ctx, sqlcgen.SkipReasonsParams{TenantID: t, CampaignID: campaign})
	if err != nil {
		return domain.Report{}, wrap("reasons", err)
	}
	out := domain.Report{Total: int(r.Total), Pending: int(r.Pending), Sending: int(r.Sending), Sent: int(r.Sent),
		Failed: int(r.Failed), Skipped: int(r.Skipped), Delivered: int(r.Delivered), Read: int(r.Read), Replied: int(r.Replied),
		Reasons: map[string]int{}}
	for _, x := range reasons {
		if x.Reason != "" {
			out.Reasons[x.Reason] += int(x.N)
		}
	}
	return out, nil
}

// Recipients implements app.Repository.
func (Repo) Recipients(ctx context.Context, campaign, after uuid.UUID, state string, limit int) ([]app.RecipientLine, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.ListRecipients(ctx, sqlcgen.ListRecipientsParams{TenantID: t, CampaignID: campaign, After: after,
		State: state, Lim: int32(limit)}) //nolint:gosec // bounded: small versions, rates and page sizes
	if err != nil {
		return nil, wrap("recipients", err)
	}
	out := make([]app.RecipientLine, 0, len(rows))
	for _, r := range rows {
		l := app.RecipientLine{ID: r.ID, ContactID: r.ContactID, Status: r.Status, ConversationID: r.ConversationID,
			SentAt: r.SentAt, Delivery: r.Delivery, Replied: r.Replied}
		if r.Reason != nil {
			l.Reason = *r.Reason
		}
		if r.ContactName != nil {
			l.ContactName = *r.ContactName
		}
		if l.Delivery == "none" || l.Delivery == "pending" {
			l.Delivery = ""
		}
		out = append(out, l)
	}
	return out, nil
}

// Keywords implements app.Repository.
func (Repo) Keywords(ctx context.Context) (domain.Keywords, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Keywords{}, err
	}
	r, err := qs.GetKeywords(ctx, t)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.DefaultKeywords(), nil
	}
	if err != nil {
		return domain.Keywords{}, wrap("keywords", err)
	}
	return toKeywords(r), nil
}

func toKeywords(r sqlcgen.TenantMarketingSetting) domain.Keywords {
	return domain.Keywords{OptOut: nonNil(r.OptOutWords), OptIn: nonNil(r.OptInWords), OptOutReply: r.OptOutReply,
		OptInReply: r.OptInReply, Version: int(r.Version)}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// SaveKeywords implements app.Repository.
func (Repo) SaveKeywords(ctx context.Context, k domain.Keywords, version int, now time.Time) (domain.Keywords, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Keywords{}, err
	}
	r, err := qs.SaveKeywords(ctx, sqlcgen.SaveKeywordsParams{TenantID: t, OptOutWords: nonNil(k.OptOut), OptOutReply: k.OptOutReply,
		OptInWords: nonNil(k.OptIn), OptInReply: k.OptInReply, Now: now, ExpectedVersion: int32(version)}) //nolint:gosec // bounded: small versions, rates and page sizes
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Keywords{}, domain.ErrVersionConflict
	}
	if err != nil {
		return domain.Keywords{}, wrap("save keywords", err)
	}
	return toKeywords(r), nil
}

// InboxProvider implements app.Repository.
func (Repo) InboxProvider(ctx context.Context, inbox uuid.UUID) (string, bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return "", false, err
	}
	r, err := qs.InboxProvider(ctx, sqlcgen.InboxProviderParams{TenantID: t, ID: inbox})
	if err != nil {
		return "", false, wrap("inbox", err)
	}
	return r.Provider, r.Archived, nil
}

// Due implements app.Repository: global, in a transaction without a company.
func (Repo) Due(ctx context.Context, now time.Time, limit int) ([]app.Due, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.DueCampaigns(ctx, sqlcgen.DueCampaignsParams{Now: now, Lim: int32(limit)}) //nolint:gosec // bounded: small versions, rates and page sizes
	if err != nil {
		return nil, wrap("due", err)
	}
	out := make([]app.Due, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.Due{TenantID: r.TenantID, ID: r.ID})
	}
	return out, nil
}

// UnsubscribeToken implements app.Repository.
func (Repo) UnsubscribeToken(ctx context.Context, recipient uuid.UUID, token string, now time.Time) (string, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return "", err
	}
	got, err := qs.UnsubscribeToken(ctx, sqlcgen.UnsubscribeTokenParams{Token: &token, Now: now, TenantID: t, ID: recipient})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", wrap("unsubscribe token", err)
	}
	return got, nil
}

// ByUnsubscribe implements app.Repository.
func (Repo) ByUnsubscribe(ctx context.Context, token string) (app.Unsubscribed, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return app.Unsubscribed{}, err
	}
	r, err := qs.RecipientByUnsubscribe(ctx, sqlcgen.RecipientByUnsubscribeParams{TenantID: t, Token: &token})
	if errors.Is(err, pgx.ErrNoRows) {
		return app.Unsubscribed{}, domain.ErrNotFound
	}
	if err != nil {
		return app.Unsubscribed{}, wrap("by unsubscribe", err)
	}
	return app.Unsubscribed{RecipientID: r.ID, CampaignID: r.CampaignID, ContactID: r.ContactID, CampaignName: r.CampaignName}, nil
}
