// Package audit writes the company audit log (spec 0050). A module calls Record inside the
// transaction of the change it audits, so the entry exists exactly when the change does. Who
// acted comes from the request (a person or an API key) or from WithActor (a rule, the AI
// assistant, the system); the address and user agent from httpx.ClientInfo. The audit module
// reads the log; nothing here reads it back.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Who can act.
const (
	ActorUser      = "user"
	ActorAPIKey    = "api_key"
	ActorRule      = "rule"
	ActorAssistant = "assistant"
	ActorSystem    = "system"
)

// Actor is who did it. Label is the name to show; empty takes the person's (or the API key's
// service user's) current name, or "Omni" for the system.
type Actor struct {
	Type  string
	ID    uuid.UUID
	Label string
}

type actorKey struct{}

// WithActor returns a context whose audited changes are made by a (a rule, the assistant or
// the system) instead of the person of the request.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// System is the actor of what omni does by itself (re-encryption, health checks).
var System = Actor{Type: ActorSystem, Label: "Omni"}

// Change is one field of the target before and after. A Secret field keeps neither value:
// the log only says it changed.
type Change struct {
	Field    string
	Old, New any
	Secret   bool
}

// Event is one audited action on one target.
type Event struct {
	Action      string
	TargetType  string
	TargetID    uuid.UUID
	TargetLabel string
	Changes     []Change
}

var (
	// ErrUnknownAction is a programming error: every action is in Actions.
	ErrUnknownAction = errors.New("audit: unknown action")
	errNoTenant      = errors.New("audit: no company in the context")
)

var fullIP atomic.Bool

// KeepFullIP keeps whole addresses (AUDIT_FULL_IP=true); by default an IPv4 address keeps its
// /24 and an IPv6 one its /48.
func KeepFullIP(on bool) { fullIP.Store(on) }

// Mask is the address as the log keeps it.
func Mask(a netip.Addr) netip.Addr {
	if !a.IsValid() || fullIP.Load() {
		return a
	}
	bits := 48
	if a.Unmap().Is4() {
		a, bits = a.Unmap(), 24
	}
	p, err := a.Prefix(bits)
	if err != nil {
		return a
	}
	return p.Addr()
}

var skipped = func() metric.Int64Counter {
	c, _ := otel.Meter("omni/audit").Int64Counter("omni.audit.skipped", metric.WithDescription("Audit entries not written: no transaction."))
	return c
}()

var recorded = func() metric.Int64Counter {
	c, _ := otel.Meter("omni/audit").Int64Counter("omni.audit.recorded", metric.WithDescription("Audit log entries written."))
	return c
}()

const (
	maxLabel     = 200
	maxUserAgent = 300
	maxValue     = 500
)

// Record writes e in the transaction of ctx, of the company of that transaction. Every
// change it records runs in a transaction of tx.Runner; without one (the fake runners of unit
// tests) it writes nothing and counts omni.audit.skipped.
func Record(ctx context.Context, e Event) error {
	if _, ok := Actions[e.Action]; !ok {
		return fmt.Errorf("%w: %q", ErrUnknownAction, e.Action)
	}
	t, err := tx.From(ctx)
	if errors.Is(err, tx.ErrNoTx) {
		skipped.Add(ctx, 1, metric.WithAttributes(attribute.String("action", e.Action)))
		return nil
	}
	if err != nil {
		return err
	}
	tenant, _, _ := tx.Scope(ctx)
	if tenant == uuid.Nil {
		if tenant, _ = ptenancy.TenantID(ctx); tenant == uuid.Nil {
			return errNoTenant
		}
	}
	actor := actorOf(ctx)
	changes, err := json.Marshal(changeMap(e.Changes))
	if err != nil {
		return err
	}
	var ip *netip.Addr
	ua := ""
	if c, ok := httpx.ClientFrom(ctx); ok {
		if c.IP.IsValid() {
			m := Mask(c.IP)
			ip = &m
		}
		ua = cut(c.UserAgent, maxUserAgent)
	}
	var actorID, targetID *uuid.UUID
	if actor.ID != uuid.Nil {
		actorID = &actor.ID
	}
	if e.TargetID != uuid.Nil {
		targetID = &e.TargetID
	}
	// The label is the name now (the key's, else the person's): it stays readable after the
	// person leaves or the key is revoked.
	_, err = t.Exec(ctx, `INSERT INTO audit_events
		(id, tenant_id, at, actor_type, actor_id, actor_label, action, target_type, target_id, target_label, changes, ip, user_agent, request_id)
		VALUES ($1, $2, $3, $4, $5,
		        COALESCE(NULLIF($6, ''), (SELECT name FROM api_keys WHERE id = $16), (SELECT display_name FROM users WHERE id = $7), 'Omni'),
		        $8, $9, $10, COALESCE(NULLIF($11, ''), (SELECT display_name FROM users WHERE id = $17), ''), $12, $13, $14, $15)`,
		uuid.Must(uuid.NewV7()), tenant, time.Now().UTC(), actor.Type, actorID, cut(actor.Label, maxLabel), actorUser(ctx),
		e.Action, e.TargetType, targetID, cut(e.TargetLabel, maxLabel), changes, ip, ua, httpx.RequestIDFrom(ctx), keyID(actor), memberID(e))
	if err != nil {
		return fmt.Errorf("audit: record %s: %w", e.Action, err)
	}
	recorded.Add(ctx, 1, metric.WithAttributes(attribute.String("action", e.Action)))
	return nil
}

// actorOf is the actor of ctx: the one set with WithActor, else the API key or the person of
// the request, else the system.
func actorOf(ctx context.Context) Actor {
	if a, ok := ctx.Value(actorKey{}).(Actor); ok {
		return a
	}
	if p, ok := auth.PrincipalFrom(ctx); ok {
		if p.IsAPIKey() {
			return Actor{Type: ActorAPIKey, ID: p.APIKeyID}
		}
		if p.UserID != uuid.Nil {
			return Actor{Type: ActorUser, ID: p.UserID}
		}
	}
	return System
}

// memberID is the user of a member target, whose name labels it when the event has none.
func memberID(e Event) *uuid.UUID {
	if e.TargetType != TargetMember || e.TargetID == uuid.Nil {
		return nil
	}
	return &e.TargetID
}

// keyID is the API key of the actor, if it is one.
func keyID(a Actor) *uuid.UUID {
	if a.Type != ActorAPIKey || a.ID == uuid.Nil {
		return nil
	}
	return &a.ID
}

// actorUser is the user whose name labels the actor: the person, or the key's service user.
func actorUser(ctx context.Context) *uuid.UUID {
	if a, ok := ctx.Value(actorKey{}).(Actor); ok && a.Type != ActorUser {
		return nil
	} else if ok {
		return &a.ID
	}
	if p, ok := auth.PrincipalFrom(ctx); ok && p.UserID != uuid.Nil {
		return &p.UserID
	}
	return nil
}

type change struct {
	Old     any  `json:"old,omitempty"`
	New     any  `json:"new,omitempty"`
	Changed bool `json:"changed,omitempty"`
}

// changeMap is the jsonb of the changes: field → old and new, a secret only "changed".
func changeMap(cs []Change) map[string]change {
	out := make(map[string]change, len(cs))
	for _, c := range cs {
		if c.Secret {
			out[c.Field] = change{Changed: true}
			continue
		}
		out[c.Field] = change{Old: value(c.Old), New: value(c.New)}
	}
	return out
}

// value bounds a text value; other values (numbers, booleans, lists) stay as they are.
func value(v any) any {
	if s, ok := v.(string); ok {
		return cut(s, maxValue)
	}
	return v
}

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}

// Diff is the changes between two values of the same fields, in field order; equal ones are
// left out. secret names the fields whose values are never kept.
func Diff(before, after map[string]any, secret ...string) []Change {
	hide := map[string]bool{}
	for _, s := range secret {
		hide[s] = true
	}
	keys := make([]string, 0, len(after))
	for k := range after {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []Change
	for _, k := range keys {
		o, n := before[k], after[k]
		if fmt.Sprint(o) == fmt.Sprint(n) {
			continue
		}
		out = append(out, Change{Field: k, Old: o, New: n, Secret: hide[k]})
	}
	return out
}

// DiffValues is Diff of two values of the same struct type, through their JSON form: fields
// are named in snake_case (DefaultLocale → default_locale) unless they carry a json tag.
// skip names fields left out (versions, timestamps); secret names fields kept as "changed".
func DiffValues(before, after any, skip []string, secret ...string) []Change {
	b, a := fields(before), fields(after)
	for _, k := range skip {
		delete(b, k)
		delete(a, k)
	}
	return Diff(b, a, secret...)
}

func fields(v any) map[string]any {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[snake(k)] = v
	}
	return out
}

func snake(s string) string {
	var b []rune
	r := []rune(s)
	for i, c := range r {
		if c >= 'A' && c <= 'Z' {
			if i > 0 && (r[i-1] < 'A' || r[i-1] > 'Z' || (i+1 < len(r) && r[i+1] >= 'a' && r[i+1] <= 'z')) && r[i-1] != '_' {
				b = append(b, '_')
			}
			c += 'a' - 'A'
		}
		b = append(b, c)
	}
	return string(b)
}
