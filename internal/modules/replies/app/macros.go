package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/replies/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// ListMacros returns the shared macros and the person's own, the personal ones first.
func (s *Service) ListMacros(ctx context.Context) ([]domain.Macro, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return nil, err
	}
	var out []domain.Macro
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.ListMacros(ctx, a.TenantID, a.UserID)
		return err
	})
	return out, err
}

// GetMacro returns one macro the person may see.
func (s *Service) GetMacro(ctx context.Context, id uuid.UUID) (domain.Macro, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return domain.Macro{}, err
	}
	var out domain.Macro
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.GetMacro(ctx, a.TenantID, id, a.UserID)
		return err
	})
	return out, err
}

// CreateMacro adds a macro of the scope. Its teams and people must exist in the company.
func (s *Service) CreateMacro(ctx context.Context, scope domain.Scope, name string, actions []domain.Action) (domain.Macro, error) {
	a, err := s.d.Auth.Authorize(ctx, PermWriteOwn)
	if err != nil {
		return domain.Macro{}, err
	}
	owner, limit, err := ownerFor(a, scope, domain.MaxPersonalMacros, domain.MaxSharedMacros)
	if err != nil {
		return domain.Macro{}, err
	}
	raw := actions
	name, actions, err = newMacro(name, actions)
	if err != nil {
		return domain.Macro{}, err
	}
	id := s.d.IDs.New()
	var out domain.Macro
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.checkReferences(ctx, raw); err != nil {
			return err
		}
		if err := s.d.Tenants.LockTenantTx(ctx); err != nil {
			return err
		}
		n, err := s.d.Repo.CountMacros(ctx, a.TenantID, owner)
		if err != nil {
			return err
		}
		if n >= limit {
			return domain.ErrLimitReached
		}
		out, err = s.d.Repo.InsertMacro(ctx, a.TenantID, id, owner, a.UserID, name, actions, s.now())
		if err != nil || owner != nil {
			return err
		}
		s.log(ctx, "macro.created", a, id)
		return audit.Record(ctx, audit.Event{Action: "macro.created", TargetType: audit.TargetMacro, TargetID: id, TargetLabel: name,
			Changes: []audit.Change{{Field: "name", New: name}, {Field: "actions", New: actions}}})
	})
	return out, err
}

// UpdateMacro replaces the name and the actions of a macro at the version the person read.
func (s *Service) UpdateMacro(ctx context.Context, id uuid.UUID, version int32, name string, actions []domain.Action) (domain.Macro, error) {
	a, err := s.d.Auth.Authorize(ctx, PermWriteOwn)
	if err != nil {
		return domain.Macro{}, err
	}
	raw := actions
	name, actions, err = newMacro(name, actions)
	if err != nil {
		return domain.Macro{}, err
	}
	var out domain.Macro
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		m, err := s.d.Repo.GetMacro(ctx, a.TenantID, id, a.UserID)
		if err != nil {
			return err
		}
		if m.OwnerID == nil && !a.Manager {
			return domain.ErrForbidden
		}
		if m.Version != version {
			return domain.ErrVersionConflict
		}
		if err := s.checkReferences(ctx, raw); err != nil {
			return err
		}
		out, err = s.d.Repo.UpdateMacro(ctx, a.TenantID, id, a.UserID, version, name, actions, s.now())
		if err != nil || m.OwnerID != nil {
			return err
		}
		s.log(ctx, "macro.updated", a, id)
		ch := audit.Diff(map[string]any{"name": m.Name, "actions": m.Actions}, map[string]any{"name": name, "actions": actions})
		if len(ch) == 0 {
			return nil
		}
		return audit.Record(ctx, audit.Event{Action: "macro.updated", TargetType: audit.TargetMacro, TargetID: id, TargetLabel: name, Changes: ch})
	})
	return out, err
}

// DeleteMacro removes a macro.
func (s *Service) DeleteMacro(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermWriteOwn)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		m, err := s.d.Repo.GetMacro(ctx, a.TenantID, id, a.UserID)
		if err != nil {
			return err
		}
		if m.OwnerID == nil && !a.Manager {
			return domain.ErrForbidden
		}
		if err := s.d.Repo.DeleteMacro(ctx, a.TenantID, id); err != nil {
			return err
		}
		if m.OwnerID != nil {
			return nil
		}
		s.log(ctx, "macro.deleted", a, id)
		return audit.Record(ctx, audit.Event{Action: "macro.deleted", TargetType: audit.TargetMacro, TargetID: id, TargetLabel: m.Name})
	})
}

func newMacro(name string, actions []domain.Action) (string, []domain.Action, error) {
	n, err := domain.NewMacroName(name)
	if err != nil {
		return "", nil, err
	}
	acts, err := domain.NewActions(actions)
	if err != nil {
		return "", nil, err
	}
	return n, acts, nil
}

// checkReferences checks, when a macro is saved, that every team and person its actions
// name exists in the company. A broken one is an invalid action.
func (s *Service) checkReferences(ctx context.Context, actions []domain.Action) error {
	teams, users := domain.References(actions)
	for _, t := range teams {
		ok, err := s.d.References.TeamExists(ctx, t)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrInvalidAction
		}
	}
	for _, u := range users {
		ok, err := s.d.References.IsCompanyMember(ctx, u)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrInvalidAction
		}
	}
	return nil
}

// ActionResult is what one action of a macro did.
type ActionResult struct {
	Index   int               `json:"index"`
	Action  domain.ActionType `json:"action"`
	Outcome domain.Outcome    `json:"outcome"`
}

// ApplyResult is what applying a macro to a conversation did. Duplicate says that the key
// had already been used and nothing was applied again.
type ApplyResult struct {
	MacroID        uuid.UUID      `json:"macro_id"`
	ConversationID uuid.UUID      `json:"conversation_id"`
	Results        []ActionResult `json:"results"`
	Duplicate      bool           `json:"-"`
}

// PreviewAction is one action of a macro as it would run on a conversation: its text with
// the variables of that conversation, and Problem when it could not be applied.
type PreviewAction struct {
	Index   int
	Action  domain.Action
	Missing []string
	Problem string
}

// Preview is what applying a macro would do to a conversation. Applicable is false when
// any action has a problem.
type Preview struct {
	Macro      domain.Macro
	Actions    []PreviewAction
	Applicable bool
}

// errDryRun rolls back the transaction of a preview.
var errDryRun = errors.New("replies: dry run")

// PreviewMacro runs the macro on the conversation in a transaction it always rolls back, so
// the problems are the ones Apply would find at that moment (spec 0024 §7).
func (s *Service) PreviewMacro(ctx context.Context, conversation, macro uuid.UUID) (Preview, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return Preview{}, err
	}
	var out Preview
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		t, err := s.d.Conversations.Lock(ctx, conversation)
		if err != nil {
			return err
		}
		m, err := s.d.Repo.GetMacro(ctx, a.TenantID, macro, a.UserID)
		if err != nil {
			return err
		}
		run, err := s.run(ctx, a, t, m, "preview-"+s.d.IDs.New().String())
		if err != nil {
			return err
		}
		out = Preview{Macro: m, Applicable: len(run.problems) == 0}
		for i := range m.Actions {
			pa := PreviewAction{Index: i, Action: run.rendered[i], Missing: run.missing[i]}
			for _, p := range run.problems {
				if p.Index == i {
					pa.Problem = p.Reason
					break
				}
			}
			out.Actions = append(out.Actions, pa)
		}
		return errDryRun
	})
	if errors.Is(err, errDryRun) {
		return out, nil
	}
	return Preview{}, err
}

// ApplyMacro applies the macro to the conversation, all or nothing, once per key (spec
// 0024 §4 and §6). version is the version of the macro the person previewed.
func (s *Service) ApplyMacro(ctx context.Context, conversation, macro uuid.UUID, version int32, key string) (ApplyResult, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return ApplyResult{}, err
	}
	key = strings.TrimSpace(key)
	if key == "" || utf8.RuneCountInString(key) > domain.MaxIdempotencyKeyLen {
		return ApplyResult{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "idempotency_key", Code: "invalid"}}}
	}
	var out ApplyResult
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The conversation row first: two applications of one key queue here, and the
		// second sees the row the first stored.
		t, err := s.d.Conversations.Lock(ctx, conversation)
		if err != nil {
			return err
		}
		prev, err := s.d.Repo.GetApplication(ctx, a.TenantID, key)
		switch {
		case err == nil:
			if prev.MacroID != macro || prev.ConversationID != conversation || prev.ActorID != a.UserID {
				return domain.ErrKeyReused
			}
			if err := json.Unmarshal(prev.Result, &out); err != nil {
				return fmt.Errorf("decode application: %w", err)
			}
			out.Duplicate = true
			return nil
		case !errors.Is(err, domain.ErrNotFound):
			return err
		}
		m, err := s.d.Repo.GetMacro(ctx, a.TenantID, macro, a.UserID)
		if err != nil {
			return err
		}
		if m.Version != version {
			return domain.ErrMacroChanged
		}
		run, err := s.run(ctx, a, t, m, key)
		if err != nil {
			return err
		}
		if len(run.problems) > 0 {
			return &domain.NotApplicableError{Problems: run.problems}
		}
		out = ApplyResult{MacroID: m.ID, ConversationID: conversation, Results: run.results}
		stored, err := json.Marshal(out)
		if err != nil {
			return err
		}
		ok, err := s.d.Repo.InsertApplication(ctx, a.TenantID, s.d.IDs.New(), key,
			Application{MacroID: m.ID, ConversationID: conversation, ActorID: a.UserID, Result: stored}, s.now())
		if err != nil {
			return err
		}
		if !ok { // impossible with the row lock above; never apply twice
			return domain.ErrKeyReused
		}
		return nil
	})
	if err != nil {
		return ApplyResult{}, err
	}
	if !out.Duplicate {
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "replies event",
			slog.String("event", "macro.applied"), slog.String("tenant_id", a.TenantID.String()),
			slog.String("actor_user_id", a.UserID.String()), slog.String("macro_id", macro.String()),
			slog.String("conversation_id", conversation.String()))
	}
	return out, nil
}

type runResult struct {
	rendered []domain.Action
	missing  [][]string
	problems []domain.Problem
	results  []ActionResult
}

// run renders the variables, checks the references again and runs every step in the
// transaction of ctx. The caller rolls back when there is any problem.
func (s *Service) run(ctx context.Context, a Actor, t Target, m domain.Macro, key string) (runResult, error) {
	vals, err := s.values(ctx, a, t, m.Actions)
	if err != nil {
		return runResult{}, err
	}
	r := runResult{rendered: make([]domain.Action, len(m.Actions)), missing: make([][]string, len(m.Actions))}
	steps := make([]Step, len(m.Actions))
	prefix := clientPrefix(key)
	for i, act := range m.Actions {
		st := Step{Action: act.Type, Tags: act.Tags, Priority: act.Priority, AssignTo: act.To}
		if act.Type == domain.ActionSendMessage || act.Type == domain.ActionAddNote {
			body, missing := domain.Render(act.Body, vals)
			act.Body = body
			st.Body = body
			st.ClientMessageID = prefix + strconv.Itoa(i)
			if len(missing) > 0 {
				r.missing[i] = missing
				r.problems = append(r.problems, domain.Problem{Index: i, Action: act.Type, Reason: domain.ReasonVariableMissing})
			}
		}
		if act.TeamID != nil {
			st.Team = *act.TeamID
		}
		if act.UserID != nil {
			st.User = *act.UserID
		}
		r.rendered[i] = act
		steps[i] = st
	}
	res, err := s.d.Conversations.Apply(ctx, t.ID, m.ID, steps)
	if err != nil {
		return runResult{}, err
	}
	for i, sr := range res {
		if sr.Problem != "" {
			if !slices.ContainsFunc(r.problems, func(p domain.Problem) bool { return p.Index == i }) {
				r.problems = append(r.problems, domain.Problem{Index: i, Action: m.Actions[i].Type, Reason: sr.Problem})
			}
			continue
		}
		o := domain.OutcomeUnchanged
		if sr.Applied {
			o = domain.OutcomeApplied
		}
		r.results = append(r.results, ActionResult{Index: i, Action: m.Actions[i].Type, Outcome: o})
	}
	slices.SortFunc(r.problems, func(x, y domain.Problem) int { return x.Index - y.Index })
	return r, nil
}

// values reads only what the texts of the macro use.
func (s *Service) values(ctx context.Context, a Actor, t Target, actions []domain.Action) (domain.Values, error) {
	used := map[string]bool{}
	for _, act := range actions {
		for _, v := range domain.UsedVariables(act.Body) {
			used[v] = true
		}
	}
	var cName, cEmail, cPhone, agent, inbox string
	var err error
	if used["contact.name"] || used["contact.first_name"] || used["contact.last_name"] || used["contact.email"] || used["contact.phone"] {
		if cName, cEmail, cPhone, err = s.d.Directory.Contact(ctx, t.ContactID); err != nil {
			return nil, err
		}
	}
	if used["agent.name"] || used["agent.first_name"] {
		if agent, err = s.d.Directory.UserName(ctx, a.UserID); err != nil {
			return nil, err
		}
	}
	if used["inbox.name"] {
		if inbox, err = s.d.Directory.InboxName(ctx, t.InboxID); err != nil {
			return nil, err
		}
	}
	return domain.NewValues(cName, cEmail, cPhone, agent, inbox, strconv.FormatInt(t.Number, 10)), nil
}

// clientPrefix derives the client message ids of a macro's messages from its idempotency
// key, so a retry never sends twice (spec 0024 §6). Hashed to fit the column.
func clientPrefix(key string) string {
	h := sha256.Sum256([]byte(key))
	return "macro-" + hex.EncodeToString(h[:16]) + "-"
}

// PurgeApplications deletes, company by company, the applications older than the window in
// which a retry may still come (spec 0024 §8). It is the daily job.
func (s *Service) PurgeApplications(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	err := s.d.Tx.WithoutTenant(ctx, "replies: list companies to purge macro applications", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	})
	if err != nil {
		return 0, err
	}
	before := s.now().Add(-domain.ApplicationsKeptForDays * 24 * time.Hour)
	var total int64
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Repo.PurgeApplications(ctx, t, before)
			total += n
			return err
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
