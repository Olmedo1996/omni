package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// BulkDeadline bounds the time an operation spends on its conversations; the ones it does
// not reach are not_processed and a retry with the same key goes on with them (spec 0026 §6).
const BulkDeadline = 15 * time.Second

// BulkAction is the one action of a bulk operation. Only the fields of its Type are used.
type BulkAction struct {
	Type         string
	User         *uuid.UUID // assign: nil = nobody
	Team         *uuid.UUID // set_team: nil = no team
	Tags         []string   // add_tags, remove_tags
	Priority     string     // set_priority
	Macro        uuid.UUID  // apply_macro
	MacroVersion int32      // apply_macro
}

// BulkRequest is a bulk operation as the person sent it.
type BulkRequest struct {
	IdempotencyKey string
	Conversations  []uuid.UUID
	Action         BulkAction
}

// BulkItem is what the operation did to one conversation. Reason is set when it failed and
// Detail, for macro_not_applicable, holds the first reason of spec 0024.
type BulkItem struct {
	ConversationID uuid.UUID
	Outcome        string
	Reason         string
	Detail         string
}

// BulkSummary counts the outcomes.
type BulkSummary struct {
	Changed, Unchanged, Failed, NotProcessed int
}

// BulkResult is the answer to a bulk operation, its items in the order of the request.
type BulkResult struct {
	OperationID uuid.UUID
	Duplicate   bool
	Summary     BulkSummary
	Items       []BulkItem
}

// BulkOperation is the stored row of an operation.
type BulkOperation struct {
	ID, Actor   uuid.UUID
	Key, Action string
	RequestHash string
	Total       int
	CreatedAt   time.Time
}

// BulkRepository is the persistence of bulk operations, in the transaction of ctx.
type BulkRepository interface {
	// InsertOperation stores the operation unless one with its key exists; it reports whether
	// it stored it.
	InsertOperation(ctx context.Context, op BulkOperation) (bool, error)
	// OperationByKey is domain.ErrNotFound when there is none.
	OperationByKey(ctx context.Context, key string) (BulkOperation, error)
	// Item is the stored outcome of the conversation in the operation; domain.ErrNotFound when none.
	Item(ctx context.Context, op, conversation uuid.UUID) (string, error)
	InsertItem(ctx context.Context, op, conversation uuid.UUID, outcome string, at time.Time) error
	// Purge deletes the operations (and their items) created before.
	Purge(ctx context.Context, before time.Time) (int64, error)
	// TenantIDs are all the companies; it runs without a company (tx.WithoutTenant).
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
}

// MacroOutcome is what applying a macro to one conversation did. Problem is the first reason
// of spec 0024 §4 when it could not be applied (and nothing was).
type MacroOutcome struct {
	Changed bool
	Problem string
}

// MacroApplier applies the macros of the replies module (spec 0024), which imports this
// module and so reaches it through this port, set by bootstrap with UseMacros.
type MacroApplier interface {
	// Version of a macro the person may see; domain.ErrMacroNotFound when there is none.
	Version(ctx context.Context, macro uuid.UUID) (int32, error)
	// Apply runs the macro on the conversation in the transaction of ctx, all or nothing,
	// once per key. A macro that changed is domain.ErrMacroChanged. When it cannot be
	// applied it returns ErrMacroNotApplicable with the outcome's Problem set, and the
	// caller rolls the transaction back.
	Apply(ctx context.Context, conversation, macro uuid.UUID, version int32, key string) (MacroOutcome, error)
}

// ErrMacroNotApplicable is what MacroApplier.Apply returns, with the outcome's Problem set,
// when the macro cannot be applied to that conversation.
var ErrMacroNotApplicable = errors.New("conversations: the macro cannot be applied")

// TxGlobal runs fn in a transaction without company, for the jobs that visit every company.
type TxGlobal interface {
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// UseMacros sets the macro port; before it apply_macro is not available.
func (s *Service) UseMacros(m MacroApplier) { s.d.Macros = m }

// errItemFailed rolls back the transaction of one conversation whose action failed.
type errItemFailed struct{ reason, detail string }

func (e *errItemFailed) Error() string { return "conversations: bulk item failed: " + e.reason }

// Bulk applies one action to up to 100 conversations, each in its own transaction with the
// same use cases an agent uses one by one, and reports what happened to each (spec 0026).
// A retry with the same key and body returns the stored outcomes and goes on with the
// conversations that have none.
func (s *Service) Bulk(ctx context.Context, r BulkRequest) (BulkResult, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return BulkResult{}, err
	}
	r, err = normalizeBulk(r)
	if err != nil {
		return BulkResult{}, err
	}
	if err := s.precheckBulk(ctx, a, r.Action); err != nil {
		return BulkResult{}, err
	}
	hash := bulkHash(r)
	start := s.d.Clock.Now()
	// The operation is stored in the transaction of the first conversation that changes, so
	// a request where every conversation fails leaves no trace. Until then its id is this one.
	op := &bulkOp{BulkOperation: BulkOperation{
		ID: s.d.IDs.New(), Actor: a.UserID, Key: r.IdempotencyKey, Action: r.Action.Type,
		RequestHash: hash, Total: len(r.Conversations), CreatedAt: start,
	}}
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		prev, err := s.d.Bulk.OperationByKey(ctx, r.IdempotencyKey)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return nil
		case err != nil:
			return err
		}
		return op.adopt(prev)
	})
	if err != nil {
		return BulkResult{}, err
	}

	out := BulkResult{Items: make([]BulkItem, len(r.Conversations))}
	deadline := start.Add(BulkDeadline)
	for i, id := range r.Conversations {
		if ctx.Err() != nil || !s.d.Clock.Now().Before(deadline) {
			out.Items[i] = BulkItem{ConversationID: id, Outcome: domain.BulkNotProcessed}
			continue
		}
		item, err := s.bulkOne(ctx, a, op, id, r.Action)
		if err != nil {
			return BulkResult{}, err
		}
		out.Items[i] = item
	}
	out.OperationID, out.Duplicate = op.ID, op.duplicate
	for _, it := range out.Items {
		switch it.Outcome {
		case domain.BulkChanged:
			out.Summary.Changed++
		case domain.BulkUnchanged:
			out.Summary.Unchanged++
		case domain.BulkFailed:
			out.Summary.Failed++
		default:
			out.Summary.NotProcessed++
		}
	}
	if !op.duplicate && out.Summary.Changed > 0 {
		// Only a bulk action that changed something is recorded. Its own short transaction: each conversation was changed in its own one above.
		if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			return audit.Record(ctx, audit.Event{Action: "bulk.applied", TargetType: audit.TargetBulk, TargetID: op.ID, TargetLabel: r.Action.Type,
				Changes: []audit.Change{{Field: "total", New: len(r.Conversations)}, {Field: "changed", New: out.Summary.Changed},
					{Field: "failed", New: out.Summary.Failed}, {Field: "not_processed", New: out.Summary.NotProcessed}}})
		}); err != nil {
			// The conversations are already changed: answer them, and say the entry is missing.
			s.d.Logger.LogAttrs(ctx, slog.LevelError, "conversations: bulk audit entry not written",
				slog.String("tenant_id", a.TenantID.String()), slog.String("operation_id", op.ID.String()), slog.String("error", err.Error()))
		}
	}
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "conversations event",
		slog.String("event", "bulk.applied"), slog.String("tenant_id", a.TenantID.String()),
		slog.String("actor_user_id", a.UserID.String()), slog.String("operation_id", op.ID.String()),
		slog.String("action", r.Action.Type), slog.Int("total", len(r.Conversations)),
		slog.Bool("duplicate", op.duplicate), slog.Int("changed", out.Summary.Changed),
		slog.Int("unchanged", out.Summary.Unchanged), slog.Int("failed", out.Summary.Failed),
		slog.Int("not_processed", out.Summary.NotProcessed),
		slog.Duration("duration", s.d.Clock.Now().Sub(start)))
	observeBulk(ctx, r.Action.Type, out.Summary, len(r.Conversations), s.d.Clock.Now().Sub(start))
	return out, nil
}

// bulkOne runs the action on one conversation in its own transaction. A failure the person
// can understand is an item with its reason; any other error stops the operation.
func (s *Service) bulkOne(ctx context.Context, a Actor, op *bulkOp, id uuid.UUID, act BulkAction) (BulkItem, error) {
	item := BulkItem{ConversationID: id}
	opID := op.ID
	err := s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		// The row lock first: a retry of the same operation queues here and then sees the
		// outcome the first one stored.
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		// The operation row, in this transaction: it stays only if this conversation's
		// outcome does. A request with the same key that stored it first wins, and this one
		// goes on as its retry.
		cand := op.BulkOperation
		cand.ID = opID
		stored, err := s.d.Bulk.InsertOperation(ctx, cand)
		if err != nil {
			return err
		}
		if !stored {
			prev, err := s.d.Bulk.OperationByKey(ctx, cand.Key)
			if err != nil {
				return err
			}
			if prev.Actor != cand.Actor || prev.RequestHash != cand.RequestHash {
				return domain.ErrBulkKeyReused
			}
			opID = prev.ID
		}
		prev, err := s.d.Bulk.Item(ctx, opID, id)
		switch {
		case err == nil:
			item.Outcome = prev
			return nil
		case !errors.Is(err, domain.ErrNotFound):
			return err
		}
		changed, err := s.bulkAction(ctx, a, opID, c, act)
		if err != nil {
			return err
		}
		item.Outcome = domain.BulkUnchanged
		if changed {
			item.Outcome = domain.BulkChanged
		}
		return s.d.Bulk.InsertItem(ctx, opID, id, item.Outcome, s.d.Clock.Now())
	})
	if err == nil {
		if opID != op.ID {
			op.ID, op.duplicate = opID, true
		}
		return item, nil
	}
	if errors.Is(err, domain.ErrBulkKeyReused) {
		return BulkItem{}, err
	}
	var f *errItemFailed
	if errors.As(err, &f) {
		return BulkItem{ConversationID: id, Outcome: domain.BulkFailed, Reason: f.reason, Detail: f.detail}, nil
	}
	if reason := bulkReason(err); reason != "" {
		return BulkItem{ConversationID: id, Outcome: domain.BulkFailed, Reason: reason}, nil
	}
	return BulkItem{}, err
}

// bulkOp is the operation of a request: the stored one, or the one it will store.
type bulkOp struct {
	BulkOperation
	duplicate bool // the key had been used with this body
}

// adopt takes the stored operation of the key, if it was this person's with this body.
func (o *bulkOp) adopt(prev BulkOperation) error {
	if prev.Actor != o.Actor || prev.RequestHash != o.RequestHash {
		return domain.ErrBulkKeyReused
	}
	o.ID, o.duplicate = prev.ID, true
	return nil
}

// bulkAction runs the action through the use cases of one conversation (the macro steps of
// spec 0024 reuse the same ones), in the transaction of ctx.
func (s *Service) bulkAction(ctx context.Context, a Actor, op uuid.UUID, c domain.Conversation, act BulkAction) (bool, error) {
	switch act.Type {
	case domain.BulkResolve:
		return s.step(ctx, a, c.ID, Step{Kind: StepResolve})
	case domain.BulkReopen:
		if c.Status == domain.StatusOpen {
			return false, nil
		}
		_, err := s.Reopen(ctx, c.ID, 0)
		return err == nil, err
	case domain.BulkAssign:
		switch {
		case act.User == nil:
			return s.step(ctx, a, c.ID, Step{Kind: StepAssignNobody})
		case *act.User == a.UserID:
			return s.step(ctx, a, c.ID, Step{Kind: StepAssignMe})
		}
		return s.step(ctx, a, c.ID, Step{Kind: StepAssignUser, User: *act.User})
	case domain.BulkSetTeam:
		team := uuid.Nil
		if act.Team != nil {
			team = *act.Team
		}
		return s.step(ctx, a, c.ID, Step{Kind: StepSetTeam, Team: team})
	case domain.BulkAddTags:
		return s.step(ctx, a, c.ID, Step{Kind: StepAddTags, Tags: act.Tags})
	case domain.BulkRemoveTags:
		return s.step(ctx, a, c.ID, Step{Kind: StepRemoveTags, Tags: act.Tags})
	case domain.BulkSetPriority:
		return s.step(ctx, a, c.ID, Step{Kind: StepSetPriority, Priority: act.Priority})
	case domain.BulkApplyMacro:
		res, err := s.d.Macros.Apply(ctx, c.ID, act.Macro, act.MacroVersion, bulkMacroKey(op, c.ID))
		if errors.Is(err, ErrMacroNotApplicable) {
			return false, &errItemFailed{reason: domain.ReasonMacroNotApplicable, detail: res.Problem}
		}
		if errors.Is(err, domain.ErrMacroChanged) {
			// The macro changed after the operation started: this conversation is not
			// processed with another version than the person chose.
			return false, &errItemFailed{reason: domain.ReasonMacroNotApplicable, detail: "macro_changed"}
		}
		return res.Changed, err
	}
	return false, domain.ErrInvalidMessage
}

// bulkMacroKey is the idempotency key of the macro application of one conversation.
func bulkMacroKey(op, conversation uuid.UUID) string {
	return "bulk-" + op.String() + "-" + conversation.String()
}

// bulkReason translates the errors of one conversation into the reasons of spec 0026 §7;
// any other error is "" and stops the operation.
func bulkReason(err error) string {
	for _, m := range []struct {
		err    error
		reason string
	}{
		{domain.ErrNotFound, domain.ReasonNotFound},
		{domain.ErrForbidden, domain.ReasonNotOwner},
		{domain.ErrNotAssignee, domain.ReasonForbidden},
		{domain.ErrInvalidTransition, domain.ReasonInvalidTransition},
		{domain.ErrConversationResolved, domain.ReasonInvalidTransition},
		{domain.ErrActiveExists, domain.ReasonActiveExists},
		{domain.ErrNotAssignable, domain.ReasonNotInboxMember},
		{domain.ErrUnknownTeam, domain.ReasonTeamNotFound},
		{domain.ErrInvalidTags, domain.ReasonTagsLimit},
		{domain.ErrVersionConflict, domain.ReasonChanged},
		{domain.ErrAlreadyClaimed, domain.ReasonChanged},
	} {
		if errors.Is(err, m.err) {
			return m.reason
		}
	}
	var me *customattrs.MissingError
	if errors.As(err, &me) {
		return domain.ReasonRequiredAttributes
	}
	return ""
}

// precheckBulk checks once what does not depend on each conversation: the team exists and
// the macro is the version the person chose.
func (s *Service) precheckBulk(ctx context.Context, a Actor, act BulkAction) error {
	switch act.Type {
	case domain.BulkSetTeam:
		if act.Team == nil {
			return nil
		}
		if s.d.Teams == nil {
			return domain.ErrUnknownTeam
		}
		return s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
			ok, err := s.d.Teams.Exists(ctx, *act.Team)
			if err == nil && !ok {
				err = domain.ErrUnknownTeam
			}
			return err
		})
	case domain.BulkApplyMacro:
		if s.d.Macros == nil {
			return domain.ErrMacroNotFound
		}
		v, err := s.d.Macros.Version(ptenancy.WithTenantID(ctx, a.TenantID), act.Macro)
		if err != nil {
			return err
		}
		if v != act.MacroVersion {
			return domain.ErrMacroChanged
		}
	}
	return nil
}

// normalizeBulk validates the request and normalises its tags.
func normalizeBulk(r BulkRequest) (BulkRequest, error) {
	var fields []domain.BulkFieldError
	r.IdempotencyKey = strings.TrimSpace(r.IdempotencyKey)
	if r.IdempotencyKey == "" || utf8.RuneCountInString(r.IdempotencyKey) > domain.MaxBulkKeyLen {
		fields = append(fields, domain.BulkFieldError{Field: "idempotency_key", Code: "invalid"})
	}
	if len(r.Conversations) > domain.MaxBulkConversations {
		return r, domain.ErrTooManyConversations
	}
	if len(r.Conversations) == 0 {
		fields = append(fields, domain.BulkFieldError{Field: "conversation_ids", Code: "required"})
	}
	seen := make(map[uuid.UUID]bool, len(r.Conversations))
	for _, id := range r.Conversations {
		if seen[id] {
			fields = append(fields, domain.BulkFieldError{Field: "conversation_ids", Code: "duplicate"})
			break
		}
		seen[id] = true
	}
	act := r.Action
	switch act.Type {
	case domain.BulkResolve, domain.BulkReopen, domain.BulkAssign, domain.BulkSetTeam:
	case domain.BulkAddTags, domain.BulkRemoveTags:
		tags, err := domain.NormalizeTags(act.Tags)
		if err != nil || len(tags) == 0 {
			fields = append(fields, domain.BulkFieldError{Field: "action.tags", Code: "invalid"})
		}
		r.Action.Tags = tags
	case domain.BulkSetPriority:
		if !domain.Priority(act.Priority).Valid() {
			fields = append(fields, domain.BulkFieldError{Field: "action.priority", Code: "invalid"})
		}
	case domain.BulkApplyMacro:
		if act.Macro == uuid.Nil || act.MacroVersion < 1 {
			fields = append(fields, domain.BulkFieldError{Field: "action.macro_id", Code: "invalid"})
		}
	default:
		fields = append(fields, domain.BulkFieldError{Field: "action.type", Code: "invalid"})
	}
	if len(fields) > 0 {
		return r, &domain.BulkValidationError{Fields: fields}
	}
	return r, nil
}

// bulkHash identifies the body of a request: the same key with another body is reused.
func bulkHash(r BulkRequest) string {
	b, _ := json.Marshal(struct { //nolint:errchkjson // plain types always marshal
		IDs    []uuid.UUID `json:"ids"`
		Action BulkAction  `json:"action"`
	}{r.Conversations, r.Action})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// PurgeBulk deletes, company by company, the bulk operations older than the window in which
// a retry may still come (spec 0026 §8). It is the daily job.
func (s *Service) PurgeBulk(ctx context.Context) (int64, error) {
	g, ok := s.d.Tx.(TxGlobal)
	if !ok {
		return 0, errors.New("conversations: the transaction runner cannot run without a company")
	}
	var tenants []uuid.UUID
	err := g.WithoutTenant(ctx, "conversations: list companies to purge bulk operations", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Bulk.TenantIDs(ctx)
		return err
	})
	if err != nil {
		return 0, err
	}
	before := s.d.Clock.Now().Add(-domain.BulkKeptForDays * 24 * time.Hour)
	var total int64
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Bulk.Purge(ctx, before)
			total += n
			return err
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// UseActAs lets the job send scheduled messages as their authors (spec 0083). Bootstrap
// calls it once the tenancy module exists.
func (s *Service) UseActAs(f ActAs) { s.d.ActAs = f }
