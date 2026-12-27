package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
)

// RuleView is a rule as the list and the editor show it.
type RuleView struct {
	domain.Rule
	// Broken: a condition or action names an inbox, person or team that no longer exists.
	Broken    bool
	LastActed *time.Time
}

// List returns the rules of the company in their order.
func (s *Service) List(ctx context.Context) ([]RuleView, error) {
	if _, err := s.d.Auth.Authorize(ctx); err != nil {
		return nil, err
	}
	var out []RuleView
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		rules, err := s.d.Repo.ListRules(ctx)
		if err != nil {
			return err
		}
		last, err := s.d.Repo.LastActed(ctx)
		if err != nil {
			return err
		}
		missing, err := s.missing(ctx, rules...)
		if err != nil {
			return err
		}
		out = make([]RuleView, len(rules))
		for i, r := range rules {
			out[i] = RuleView{Rule: r, Broken: broken(r, missing)}
			if t, ok := last[r.ID]; ok {
				out[i].LastActed = &t
			}
		}
		return nil
	})
	return out, err
}

// Get returns one rule.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (RuleView, error) {
	if _, err := s.d.Auth.Authorize(ctx); err != nil {
		return RuleView{}, err
	}
	var out RuleView
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		r, err := s.d.Repo.GetRule(ctx, id)
		if err != nil {
			return err
		}
		missing, err := s.missing(ctx, r)
		if err != nil {
			return err
		}
		out = RuleView{Rule: r, Broken: broken(r, missing)}
		return nil
	})
	return out, err
}

// Create adds a rule at the end of the order, inactive unless active.
func (s *Service) Create(ctx context.Context, f domain.Fields, active bool) (domain.Rule, error) {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return domain.Rule{}, err
	}
	f, err = s.validate(f)
	if err != nil {
		return domain.Rule{}, err
	}
	var out domain.Rule
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The company lock makes the count and the position exact under concurrency.
		if err := s.d.Tenants.LockTenantTx(ctx); err != nil {
			return err
		}
		if err := s.checkRefs(ctx, f); err != nil {
			return err
		}
		n, err := s.d.Repo.CountRules(ctx)
		if err != nil {
			return err
		}
		if n >= domain.MaxRules {
			return domain.ErrLimitReached
		}
		pos, err := s.d.Repo.NextPosition(ctx)
		if err != nil {
			return err
		}
		now, uid := s.now(), a.UserID
		out, err = s.d.Repo.InsertRule(ctx, domain.Rule{
			ID: s.d.IDs.New(), TenantID: a.TenantID, Name: f.Name, Description: f.Description, Event: f.Event,
			WaitMinutes: f.WaitMinutes, Conditions: f.Conditions, Actions: f.Actions, Position: pos, StopAfterMatch: f.StopAfterMatch,
			Active: active, Version: 1, UpdatedBy: &uid, CreatedAt: now, UpdatedAt: now,
		})
		if err != nil {
			return err
		}
		return recordRule(ctx, "rule.created", domain.Rule{}, out)
	})
	if err == nil {
		s.audit(ctx, a, "automation.created", out.ID, out.Version)
	}
	return out, err
}

// Update replaces the fields of a rule at the version the person read.
func (s *Service) Update(ctx context.Context, id uuid.UUID, version int32, f domain.Fields) (domain.Rule, error) {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return domain.Rule{}, err
	}
	f, err = s.validate(f)
	if err != nil {
		return domain.Rule{}, err
	}
	var out domain.Rule
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.checkRefs(ctx, f); err != nil {
			return err
		}
		cur, err := s.d.Repo.GetRule(ctx, id)
		if err != nil {
			return err
		}
		out, err = s.d.Repo.UpdateRule(ctx, id, version, f, a.UserID, s.now())
		if err != nil {
			return err
		}
		if err := s.discardWaits(ctx, cur, out); err != nil {
			return err
		}
		return recordRule(ctx, "rule.updated", cur, out)
	})
	if err == nil {
		s.audit(ctx, a, "automation.updated", out.ID, out.Version)
	}
	return out, err
}

// SetActive turns a rule on or off.
func (s *Service) SetActive(ctx context.Context, id uuid.UUID, active bool) (domain.Rule, error) {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return domain.Rule{}, err
	}
	var out domain.Rule
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.GetRule(ctx, id)
		if err != nil {
			return err
		}
		out, err = s.d.Repo.SetActive(ctx, id, active, a.UserID, s.now())
		if err != nil || cur.Active == out.Active {
			return err
		}
		if err := s.discardWaits(ctx, cur, out); err != nil {
			return err
		}
		action := "rule.deactivated"
		if out.Active {
			action = "rule.activated"
		}
		return recordRule(ctx, action, cur, out)
	})
	if err == nil {
		event := "automation.deactivated"
		if active {
			event = "automation.activated"
		}
		s.audit(ctx, a, event, out.ID, out.Version)
	}
	return out, err
}

// Clone copies a rule, inactive, at the end of the order, named «Copia de …».
func (s *Service) Clone(ctx context.Context, id uuid.UUID, prefix string) (domain.Rule, error) {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return domain.Rule{}, err
	}
	var out domain.Rule
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Tenants.LockTenantTx(ctx); err != nil {
			return err
		}
		src, err := s.d.Repo.GetRule(ctx, id)
		if err != nil {
			return err
		}
		n, err := s.d.Repo.CountRules(ctx)
		if err != nil {
			return err
		}
		if n >= domain.MaxRules {
			return domain.ErrLimitReached
		}
		pos, err := s.d.Repo.NextPosition(ctx)
		if err != nil {
			return err
		}
		now, uid := s.now(), a.UserID
		for i := 1; ; i++ {
			name := cloneName(prefix, src.Name, i)
			out, err = s.d.Repo.InsertRule(ctx, domain.Rule{
				ID: s.d.IDs.New(), TenantID: a.TenantID, Name: name, Description: src.Description, Event: src.Event, WaitMinutes: src.WaitMinutes,
				Conditions: src.Conditions, Actions: src.Actions, Position: pos, StopAfterMatch: src.StopAfterMatch,
				Version: 1, UpdatedBy: &uid, CreatedAt: now, UpdatedAt: now,
			})
			if err == nil {
				return recordRule(ctx, "rule.created", domain.Rule{}, out)
			}
			if !errors.Is(err, domain.ErrNameTaken) || i >= 20 {
				return err
			}
		}
	})
	if err == nil {
		s.audit(ctx, a, "automation.cloned", out.ID, out.Version)
	}
	return out, err
}

// cloneName is «Copia de X», then «Copia de X (2)»…, cut to the longest name.
func cloneName(prefix, name string, n int) string {
	out := prefix + " " + name
	if n > 1 {
		out += " (" + strconv.Itoa(n) + ")"
	}
	if r := []rune(out); len(r) > domain.MaxNameLen {
		out = string(r[:domain.MaxNameLen])
	}
	return out
}

// Delete removes a rule; its history stays until the retention.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.GetRule(ctx, id)
		if err != nil {
			return err
		}
		if err := s.d.Repo.DeleteRule(ctx, id); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "rule.deleted", TargetType: audit.TargetRule, TargetID: id, TargetLabel: cur.Name})
	})
	if err == nil {
		s.audit(ctx, a, "automation.deleted", id, 0)
	}
	return err
}

// Reorder sets the order of every rule of the company: ids must name each one once.
func (s *Service) Reorder(ctx context.Context, ids []uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Tenants.LockTenantTx(ctx); err != nil {
			return err
		}
		rules, err := s.d.Repo.ListRules(ctx)
		if err != nil {
			return err
		}
		if len(ids) != len(rules) {
			return domain.ErrInvalidOrder
		}
		for _, r := range rules {
			if !slices.Contains(ids, r.ID) {
				return domain.ErrInvalidOrder
			}
		}
		return s.d.Repo.SetPositions(ctx, ids, s.now())
	})
	if err == nil {
		s.audit(ctx, a, "automation.reordered", uuid.Nil, 0)
	}
	return err
}

// RunsPage is a page of the history of a rule.
type RunsPage struct {
	Items []RunRecord
	Next  *RunCursor
}

// Runs returns the history of a rule, newest first.
func (s *Service) Runs(ctx context.Context, rule uuid.UUID, after *RunCursor, limit int) (RunsPage, error) {
	if _, err := s.d.Auth.Authorize(ctx); err != nil {
		return RunsPage{}, err
	}
	limit = min(max(limit, 1), 100)
	var out RunsPage
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.GetRule(ctx, rule); err != nil { // a deleted rule's history is only kept for the record
			return err
		}
		items, err := s.d.Repo.ListRuns(ctx, rule, after, limit+1)
		if err != nil {
			return err
		}
		if len(items) > limit {
			items = items[:limit]
			last := items[len(items)-1]
			out.Next = &RunCursor{At: last.CreatedAt, ID: last.ID}
		}
		out.Items = items
		return nil
	})
	return out, err
}

// validate normalises the fields and checks the variables of the texts.
func (s *Service) validate(f domain.Fields) (domain.Fields, error) {
	f, err := f.Normalize()
	if err != nil {
		return domain.Fields{}, err
	}
	for i, act := range f.Actions {
		if act.Body != "" && s.d.Texts.CheckVariables(act.Body) != "" {
			return domain.Fields{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "actions[" + strconv.Itoa(i) + "].body", Code: "unknown_variable"}}}
		}
	}
	return f, nil
}

// checkRefs refuses a rule that names an inbox, person or team outside the company (§11).
func (s *Service) checkRefs(ctx context.Context, f domain.Fields) error {
	r := mergeRefs(f.Conditions.Refs(), domain.ActionRefs(f.Actions))
	missing, err := s.d.References.Missing(ctx, r)
	if err != nil {
		return err
	}
	for _, id := range r.Policies {
		if missing[id] {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "actions", Code: "unknown_policy"}}}
		}
	}
	for _, id := range r.Flows {
		if missing[id] {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "actions", Code: "unknown_flow"}}}
		}
	}
	if len(missing) > 0 {
		return &domain.ValidationError{Fields: []domain.FieldError{{Field: "conditions", Code: "unknown_reference"}}}
	}
	return nil
}

// missing returns the references of the rules that no longer exist.
func (s *Service) missing(ctx context.Context, rules ...domain.Rule) (map[uuid.UUID]bool, error) {
	var r domain.References
	for _, rule := range rules {
		r = mergeRefs(r, mergeRefs(rule.Conditions.Refs(), domain.ActionRefs(rule.Actions)))
	}
	if len(r.Inboxes)+len(r.Users)+len(r.Teams)+len(r.Policies)+len(r.Flows) == 0 {
		return nil, nil
	}
	return s.d.References.Missing(ctx, r)
}

func broken(r domain.Rule, missing map[uuid.UUID]bool) bool {
	if len(missing) == 0 {
		return false
	}
	if r.Conditions.Broken(missing) {
		return true
	}
	refs := domain.ActionRefs(r.Actions)
	ids := append(append(refs.Users, refs.Teams...), refs.Policies...)
	return slices.ContainsFunc(ids, func(id uuid.UUID) bool { return missing[id] })
}

func mergeRefs(a, b domain.References) domain.References {
	add := func(into []uuid.UUID, from []uuid.UUID) []uuid.UUID {
		for _, id := range from {
			if !slices.Contains(into, id) {
				into = append(into, id)
			}
		}
		return into
	}
	return domain.References{Inboxes: add(a.Inboxes, b.Inboxes), Users: add(a.Users, b.Users), Teams: add(a.Teams, b.Teams),
		Policies: add(a.Policies, b.Policies), Flows: add(a.Flows, b.Flows)}
}

// audit logs a change of a rule (§10): ids, never texts.
// ruleView is what the audit log keeps of a rule (spec 0050).
type ruleView struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	Event          string `json:"event"`
	WaitMinutes    *int   `json:"wait_minutes,omitempty"`
	Conditions     any    `json:"conditions"`
	Actions        any    `json:"actions"`
	StopAfterMatch bool   `json:"stop_after_match"`
	Active         bool   `json:"active"`
}

func viewOfRule(r domain.Rule) ruleView {
	if r.ID == uuid.Nil {
		return ruleView{}
	}
	return ruleView{Name: r.Name, Description: r.Description, Event: string(r.Event), WaitMinutes: r.WaitMinutes, Conditions: r.Conditions,
		Actions: r.Actions, StopAfterMatch: r.StopAfterMatch, Active: r.Active}
}

// recordRule writes the audit entry of a change of a rule, in the transaction of ctx.
func recordRule(ctx context.Context, action string, before, after domain.Rule) error {
	ch := audit.DiffValues(viewOfRule(before), viewOfRule(after), nil)
	if action == "rule.updated" && len(ch) == 0 {
		return nil
	}
	return audit.Record(ctx, audit.Event{Action: action, TargetType: audit.TargetRule, TargetID: after.ID, TargetLabel: after.Name, Changes: ch})
}

func (s *Service) audit(ctx context.Context, a Actor, event string, rule uuid.UUID, version int32) {
	attrs := []slog.Attr{
		slog.String("event", event), slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
	}
	if rule != uuid.Nil {
		attrs = append(attrs, slog.String("rule_id", rule.String()), slog.Int("version", int(version)))
	}
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "automations event", attrs...)
}
