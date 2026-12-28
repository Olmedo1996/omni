package app

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// External actions (spec 0064 §4.3).

// ExternalRepository keeps the external actions and the questions for the customer's yes, in
// the transaction of ctx.
type ExternalRepository interface {
	ListExternal(ctx context.Context, tenant uuid.UUID) ([]domain.ExternalAction, error)
	CountExternal(ctx context.Context, tenant uuid.UUID) (int, error)
	GetExternal(ctx context.Context, tenant, id uuid.UUID) (domain.ExternalAction, domain.ExternalSealed, error)
	InsertExternal(ctx context.Context, tenant uuid.UUID, a domain.ExternalAction, s domain.ExternalSealed, by uuid.UUID, now time.Time) (domain.ExternalAction, error)
	UpdateExternal(ctx context.Context, tenant uuid.UUID, a domain.ExternalAction, version int32, keep bool, s domain.ExternalSealed, by uuid.UUID, now time.Time) (domain.ExternalAction, error)
	RotateExternalSecret(ctx context.Context, tenant, id uuid.UUID, sealed []byte, key int16, by uuid.UUID, now time.Time) (domain.ExternalAction, error)
	DeleteExternal(ctx context.Context, tenant, id uuid.UUID) (bool, error)
	TouchExternal(ctx context.Context, tenant, id uuid.UUID, status string, now time.Time) error
	PendingConfirmation(ctx context.Context, tenant, conversation uuid.UUID) (domain.Confirmation, error)
	AskConfirmation(ctx context.Context, tenant uuid.UUID, c domain.Confirmation, now time.Time) error
	DecideConfirmation(ctx context.Context, tenant, id uuid.UUID, state string, now time.Time) error
}

// CallRequest is a call to a system of the company, signed and ready to go.
type CallRequest struct {
	Method, URL string
	Headers     map[string]string
	Body        []byte
}

// CallResponse is what came of a call. Error is a fixed code (timeout, tls, dns,
// private_network, connection_failed, too_large, redirect), never the destination's words.
type CallResponse struct {
	Status   int
	Body     []byte
	Duration time.Duration
	Error    string
}

// OK reports whether the system answered with success.
func (r CallResponse) OK() bool { return r.Error == "" && r.Status >= 200 && r.Status < 300 }

// StatusText is how the call is shown: the HTTP status or the error code.
func (r CallResponse) StatusText() string {
	if r.Error != "" {
		return r.Error
	}
	return strconv.Itoa(r.Status)
}

// Caller makes the calls (spec 0064 §5.5): 3 s to connect, 10 s in all, 256 KB of answer, no
// redirects and no private network unless allowed.
type Caller interface {
	Call(ctx context.Context, r CallRequest) CallResponse
}

// Limiter counts the calls of a company (spec 0064 §5.5); *ratelimit.KeyedLimiter.
type Limiter interface {
	Allow(ctx context.Context, policy, value string) (bool, time.Duration)
}

// Identities reads the customer's identity on the channel of a conversation (spec 0064
// §5.4), in the transaction of ctx: empty for a channel whose sender cannot be trusted.
type Identities interface {
	Identity(ctx context.Context, conversation uuid.UUID) (domain.Identity, error)
}

// RateLimitPolicy is the name of the limit of calls per company.
const RateLimitPolicy = "ai_action_call"

// Purposes of the sealed values of an action (credcrypt.AAD).
const (
	externalAuthPurpose   = "ai_action_auth"
	externalSecretPurpose = "ai_action_secret"
)

var externalCalls, _ = meter.Int64Counter("omni.ai.assistant.external_calls",
	metric.WithDescription("Calls of the assistant to the company's systems, by outcome (spec 0064)"))

// UseExternal connects the external actions: the calls, the limit and the identity of the
// channel. allowPrivate is AI_ACTIONS_ALLOW_PRIVATE_NETWORK.
func (s *Service) UseExternal(repo ExternalRepository, c Caller, l Limiter, ids Identities, allowPrivate bool) {
	s.d.External, s.d.Caller, s.d.Limiter, s.d.Identities, s.d.ExternalPrivate = repo, c, l, ids, allowPrivate
}

// externalSkip are the fields the audit log leaves out.
var externalSkip = []string{"id", "has_credential", "version", "last_called_at", "last_status", "created_at", "updated_at"}

// ListExternal is the company's external actions.
func (s *Service) ListExternal(ctx context.Context) ([]domain.ExternalAction, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return nil, err
	}
	if s.d.External == nil {
		return []domain.ExternalAction{}, nil
	}
	var out []domain.ExternalAction
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		out, err = s.d.External.ListExternal(ctx, a.TenantID)
		return err
	})
	return out, err
}

// GetExternal is one external action.
func (s *Service) GetExternal(ctx context.Context, id uuid.UUID) (domain.ExternalAction, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.ExternalAction{}, err
	}
	if s.d.External == nil {
		return domain.ExternalAction{}, domain.ErrNotFound
	}
	var out domain.ExternalAction
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		out, _, err = s.d.External.GetExternal(ctx, a.TenantID, id)
		return err
	})
	return out, err
}

func (s *Service) sealCredential(tenant, id uuid.UUID, cred *string) (domain.ExternalSealed, error) {
	var sealed domain.ExternalSealed
	if cred == nil || *cred == "" {
		return sealed, nil
	}
	blob, kid, err := s.d.Keyring.Seal([]byte(*cred), credcrypt.AAD(tenant, id, externalAuthPurpose))
	if err != nil {
		return sealed, err
	}
	sealed.Auth, sealed.AuthKeyID = blob, &kid
	return sealed, nil
}

func (s *Service) newSecret(tenant, id uuid.UUID) (string, []byte, int16, error) {
	secret, err := domain.NewExternalSecret()
	if err != nil {
		return "", nil, 0, err
	}
	blob, kid, err := s.d.Keyring.Seal([]byte(secret), credcrypt.AAD(tenant, id, externalSecretPurpose))
	return secret, blob, kid, err
}

func fromInput(id uuid.UUID, in domain.ExternalInput) domain.ExternalAction {
	return domain.ExternalAction{
		ID: id, Name: in.Name, Description: in.Description, Method: in.Method, URL: in.URL,
		AuthKind: in.AuthKind, AuthHeader: in.AuthHeader, Headers: in.Headers, Params: in.Params,
		Identity: in.Identity, Body: in.Body, Fields: in.Fields, Enabled: in.Enabled,
	}
}

// CreateExternal adds an external action; the signing secret is returned this once.
func (s *Service) CreateExternal(ctx context.Context, in domain.ExternalInput) (domain.ExternalAction, string, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.ExternalAction{}, "", err
	}
	if s.d.External == nil {
		return domain.ExternalAction{}, "", domain.ErrDisabled
	}
	in = in.Normalize()
	if in.AuthKind == domain.AuthNone {
		in.Credential = nil
	}
	if err := in.Validate(false, s.d.ExternalPrivate); err != nil {
		return domain.ExternalAction{}, "", err
	}
	id := s.d.IDs.New()
	var (
		out    domain.ExternalAction
		secret string
	)
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		n, err := s.d.External.CountExternal(ctx, a.TenantID)
		if err != nil {
			return err
		}
		if n >= domain.MaxExternalActions {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "actions", Code: "limit"}}}
		}
		sealed, err := s.sealCredential(a.TenantID, id, in.Credential)
		if err != nil {
			return err
		}
		var blob []byte
		if secret, blob, sealed.SecretKey, err = s.newSecret(a.TenantID, id); err != nil {
			return err
		}
		sealed.Secret = blob
		if out, err = s.d.External.InsertExternal(ctx, a.TenantID, fromInput(id, in), sealed, a.UserID, s.d.Clock.Now()); err != nil {
			return err
		}
		ch := audit.DiffValues(domain.ExternalAction{}, out, externalSkip)
		if in.Credential != nil {
			ch = append(ch, audit.Change{Field: "credential", Secret: true})
		}
		return audit.Record(ctx, audit.Event{Action: "ai.action_created", TargetType: audit.TargetAIAction, TargetID: out.ID, TargetLabel: out.Name, Changes: ch})
	})
	if err != nil {
		return domain.ExternalAction{}, "", err
	}
	s.audit(ctx, a, "ai.action_created", slog.String("action_id", out.ID.String()), slog.String("method", out.Method))
	return out, secret, nil
}

// UpdateExternal changes an external action at the version read. A nil credential keeps the
// saved one; a change of the kind of authentication without one asks for it.
func (s *Service) UpdateExternal(ctx context.Context, id uuid.UUID, version int32, in domain.ExternalInput) (domain.ExternalAction, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.ExternalAction{}, err
	}
	if s.d.External == nil {
		return domain.ExternalAction{}, domain.ErrNotFound
	}
	in = in.Normalize()
	var out domain.ExternalAction
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		before, _, err := s.d.External.GetExternal(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		has := before.HasCredential && before.AuthKind == in.AuthKind
		if in.AuthKind == domain.AuthNone {
			in.Credential, has = nil, false
		}
		if err := in.Validate(has, s.d.ExternalPrivate); err != nil {
			return err
		}
		keep := in.Credential == nil && in.AuthKind != domain.AuthNone
		sealed, err := s.sealCredential(a.TenantID, id, in.Credential)
		if err != nil {
			return err
		}
		if out, err = s.d.External.UpdateExternal(ctx, a.TenantID, fromInput(id, in), version, keep, sealed, a.UserID, s.d.Clock.Now()); err != nil {
			return err
		}
		ch := audit.DiffValues(before, out, externalSkip)
		if in.Credential != nil {
			ch = append(ch, audit.Change{Field: "credential", Secret: true})
		}
		if len(ch) == 0 {
			return nil
		}
		return audit.Record(ctx, audit.Event{Action: "ai.action_updated", TargetType: audit.TargetAIAction, TargetID: id, TargetLabel: out.Name, Changes: ch})
	})
	if err == nil {
		s.audit(ctx, a, "ai.action_updated", slog.String("action_id", id.String()), slog.Bool("credential_changed", in.Credential != nil))
	}
	return out, err
}

// DeleteExternal deletes an external action; a question waiting for its yes goes with it.
func (s *Service) DeleteExternal(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return err
	}
	if s.d.External == nil {
		return domain.ErrNotFound
	}
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		before, _, err := s.d.External.GetExternal(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if _, err := s.d.External.DeleteExternal(ctx, a.TenantID, id); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "ai.action_deleted", TargetType: audit.TargetAIAction, TargetID: id, TargetLabel: before.Name})
	})
	if err == nil {
		s.audit(ctx, a, "ai.action_deleted", slog.String("action_id", id.String()))
	}
	return err
}

// RotateExternalSecret gives the action a new signing secret, returned this once; the old
// one stops working at once.
func (s *Service) RotateExternalSecret(ctx context.Context, id uuid.UUID) (domain.ExternalAction, string, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.ExternalAction{}, "", err
	}
	if s.d.External == nil {
		return domain.ExternalAction{}, "", domain.ErrNotFound
	}
	var (
		out    domain.ExternalAction
		secret string
	)
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		if _, _, err := s.d.External.GetExternal(ctx, a.TenantID, id); err != nil {
			return err
		}
		var (
			blob []byte
			kid  int16
		)
		if secret, blob, kid, err = s.newSecret(a.TenantID, id); err != nil {
			return err
		}
		if out, err = s.d.External.RotateExternalSecret(ctx, a.TenantID, id, blob, kid, a.UserID, s.d.Clock.Now()); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "ai.action_secret_rotated", TargetType: audit.TargetAIAction, TargetID: id, TargetLabel: out.Name,
			Changes: []audit.Change{{Field: "secret", Secret: true}}})
	})
	if err != nil {
		return domain.ExternalAction{}, "", err
	}
	s.audit(ctx, a, "ai.action_secret_rotated", slog.String("action_id", id.String()))
	return out, secret, nil
}

// ExternalTest is what a test call of an action found: the status, the time, what the AI
// would read and the answer itself (cut), to choose its fields.
type ExternalTest struct {
	OK       bool
	Status   string
	Duration time.Duration
	Result   string
	Body     string
	// Problem is an invalid example value (its param), when no call was made.
	Problem *domain.InputError
}

// maxTestBody is what the test shows of the answer.
const maxTestBody = 16 << 10

// TestExternal calls the action for real with example values, as the assistant would; the
// identity is the example the admin gives. A POST changes something in the company's system.
func (s *Service) TestExternal(ctx context.Context, id uuid.UUID, input map[string]any, ident domain.Identity) (ExternalTest, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return ExternalTest{}, err
	}
	if s.d.External == nil {
		return ExternalTest{}, domain.ErrNotFound
	}
	var (
		act    domain.ExternalAction
		sealed domain.ExternalSealed
	)
	tctx := ptenancy.WithTenantID(ctx, a.TenantID)
	if err := s.d.Tx.WithTenant(tctx, func(ctx context.Context) error {
		act, sealed, err = s.d.External.GetExternal(ctx, a.TenantID, id)
		return err
	}); err != nil {
		return ExternalTest{}, err
	}
	in, err := act.CheckInput(input)
	var ie *domain.InputError
	if errors.As(err, &ie) {
		return ExternalTest{Problem: ie}, nil
	}
	if err != nil {
		return ExternalTest{}, err
	}
	ident.Phone, ident.Identifier = strings.TrimSpace(ident.Phone), strings.TrimSpace(ident.Identifier)
	if !act.Offered(ident) {
		return ExternalTest{Problem: &domain.InputError{Field: "identity", Code: "required"}}, nil
	}
	res, text, ok := s.callExternal(tctx, a.TenantID, act, sealed, in, ident, "test:"+s.d.IDs.New().String())
	body := string(res.Body)
	if len(body) > maxTestBody {
		body = body[:maxTestBody]
	}
	return ExternalTest{OK: ok, Status: res.StatusText(), Duration: res.Duration, Result: text, Body: body}, nil
}

// callExternal signs and makes one call with the values already checked, outside any
// transaction, and records how it went on the action. ok is false for a failure; text is
// what the model reads.
func (s *Service) callExternal(ctx context.Context, tenant uuid.UUID, act domain.ExternalAction, sealed domain.ExternalSealed, input map[string]any, ident domain.Identity, idem string) (CallResponse, string, bool) {
	fail := func(code string) (CallResponse, string, bool) {
		externalCalls.Add(ctx, 1, metric.WithAttributes(attribute.String("outcome", code)))
		return CallResponse{Error: code}, "", false
	}
	if s.d.Caller == nil {
		return fail("unavailable")
	}
	if s.d.Limiter != nil {
		if ok, _ := s.d.Limiter.Allow(ctx, RateLimitPolicy, tenant.String()); !ok {
			return fail("rate_limited")
		}
	}
	req, err := act.Render(input, ident)
	if err != nil {
		return fail("invalid_request")
	}
	secret, err := s.d.Keyring.Open(sealed.Secret, credcrypt.AAD(tenant, act.ID, externalSecretPurpose), sealed.SecretKey)
	if err != nil {
		return fail("secret_unavailable")
	}
	h := map[string]string{
		"Accept": "application/json", "X-Omni-Action": act.ID.String(), "Idempotency-Key": idem,
		"X-Omni-Signature": domain.Signature(string(secret), s.d.Clock.Now(), req.Body),
	}
	for _, x := range act.Headers {
		h[x.Name] = x.Value
	}
	if req.Method == domain.MethodPost {
		h["Content-Type"] = "application/json"
	}
	if act.AuthKind != domain.AuthNone && sealed.AuthKeyID != nil {
		cred, err := s.d.Keyring.Open(sealed.Auth, credcrypt.AAD(tenant, act.ID, externalAuthPurpose), *sealed.AuthKeyID)
		if err != nil {
			return fail("secret_unavailable")
		}
		switch act.AuthKind {
		case domain.AuthBearer:
			h["Authorization"] = "Bearer " + string(cred)
		case domain.AuthBasic:
			h["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString(cred)
		case domain.AuthHeader:
			h[act.AuthHeader] = string(cred)
		}
	}
	res := s.d.Caller.Call(ctx, CallRequest{Method: req.Method, URL: req.URL, Headers: h, Body: req.Body})
	text, ok := "", res.OK()
	if ok {
		if text, ok = act.Result(res.Body); !ok {
			res.Error = "invalid_response"
		}
	}
	outcome := "ok"
	if !ok {
		outcome = res.StatusText()
	}
	externalCalls.Add(ctx, 1, metric.WithAttributes(attribute.String("outcome", outcome)))
	// No content of the call is logged: the action, the status and the time.
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "ai external action",
		slog.String("tenant_id", tenant.String()), slog.String("action_id", act.ID.String()),
		slog.String("status", res.StatusText()), slog.Duration("duration", res.Duration))
	if err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenant), func(ctx context.Context) error {
		return s.d.External.TouchExternal(ctx, tenant, act.ID, res.StatusText(), s.d.Clock.Now())
	}); err != nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "ai external action: touch failed", slog.String("error", err.Error()))
	}
	return res, text, ok
}

// offered are the enabled actions the conversation can use, with their sealed values, in the
// transaction of ctx: one that needs an identity the channel does not give is left out.
func (s *Service) offered(ctx context.Context, tenant uuid.UUID, ident domain.Identity) ([]domain.ExternalAction, error) {
	if s.d.External == nil {
		return nil, nil
	}
	all, err := s.d.External.ListExternal(ctx, tenant)
	if err != nil {
		return nil, err
	}
	var out []domain.ExternalAction
	for _, a := range all {
		if a.Enabled && a.Offered(ident) {
			out = append(out, a)
		}
	}
	return out, nil
}

// ActionRecord is what the timeline says of an external action.
type ActionRecord struct {
	Kind, Name, Outcome string
}

// externalTurn is what the external actions did in a turn.
type externalTurn struct {
	results  []domain.ExternalResult
	records  []ActionRecord
	failures int
	// asked: a question for the customer's yes went out; the turn is over.
	asked bool
	// retry: the conversation changed meanwhile (a person took it, another reply came).
	retry bool
	// closed: the channel takes no free text now, so the question could not go.
	closed bool
}

// confirmPending decides the question waiting for the customer's yes with their message:
// a yes makes the call, anything else leaves it undone (spec 0064 §4.3 step 4).
func (s *Service) confirmPending(ctx context.Context, tenant, conversation uuid.UUID, c domain.Confirmation, offered []domain.ExternalAction, ident domain.Identity, t domain.Transcript) (externalTurn, error) {
	var out externalTurn
	var act *domain.ExternalAction
	for i := range offered {
		if offered[i].ID == c.ActionID {
			act = &offered[i]
		}
	}
	now := s.d.Clock.Now()
	state := domain.ConfirmDeclined
	switch {
	case act == nil:
		state = domain.ConfirmCancelled
	case now.Sub(c.CreatedAt) > domain.ExternalConfirmWindow:
		state = domain.ConfirmExpired
	case domain.ConfirmAnswer(domain.FirstCustomerReply(t)) == domain.AnswerYes:
		state = domain.ConfirmConfirmed
	}
	var sealed domain.ExternalSealed
	err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenant), func(ctx context.Context) error {
		if err := s.d.External.DecideConfirmation(ctx, tenant, c.ID, state, now); err != nil {
			return err
		}
		if state == domain.ConfirmConfirmed {
			_, sl, err := s.d.External.GetExternal(ctx, tenant, act.ID)
			sealed = sl
			return err
		}
		return nil
	})
	if errors.Is(err, domain.ErrNotFound) {
		return externalTurn{}, nil // another job decided it
	}
	if err != nil {
		return externalTurn{}, err
	}
	if act == nil {
		return out, nil
	}
	if state != domain.ConfirmConfirmed {
		out.results = append(out.results, domain.ExternalResult{Name: act.Name, Unconfirmed: true})
		out.records = append(out.records, ActionRecord{Kind: domain.ActionExternal, Name: act.Name, Outcome: domain.OutcomeUnconfirmed})
		return out, nil
	}
	in, err := act.CheckInput(c.Input)
	if err != nil {
		in = map[string]any{}
	}
	_, text, ok := s.callExternal(ctx, tenant, *act, sealed, in, ident, domain.IdempotencyKey(conversation, c.AskedSeq, act.ID))
	if !ok {
		out.failures++
		out.results = append(out.results, domain.ExternalResult{Name: act.Name, Failed: true})
		out.records = append(out.records, ActionRecord{Kind: domain.ActionExternal, Name: act.Name, Outcome: domain.OutcomeFailed})
		return out, nil
	}
	out.results = append(out.results, domain.ExternalResult{Name: act.Name, Text: text})
	out.records = append(out.records, ActionRecord{Kind: domain.ActionExternal, Name: act.Name, Outcome: domain.OutcomeConfirmed})
	return out, nil
}

// runCalls does what the model asked: the reads at once (at most 3), or one change after a
// question for the customer's yes, which ends the turn.
func (s *Service) runCalls(ctx context.Context, a domain.Assistant, tenant, conversation uuid.UUID, st AttendedState, calls []domain.ExternalCall, ident domain.Identity) (externalTurn, error) {
	var out externalTurn
	seq := st.LastIncomingSeq
	// A change goes alone, after the customer's yes.
	for _, c := range calls {
		if c.Action < 1 || c.Action > len(a.External) || !a.External[c.Action-1].Changes() {
			continue
		}
		act := a.External[c.Action-1]
		in, err := act.CheckInput(c.Input)
		if err != nil {
			out.failures++
			out.results = append(out.results, domain.ExternalResult{Name: act.Name, Failed: true})
			return out, nil
		}
		q := strings.TrimSpace(c.Confirm)
		if q == "" {
			q = "¿Confirmas que use «" + act.Name + "»?"
		}
		conf := domain.Confirmation{ID: s.d.IDs.New(), ConversationID: conversation, ActionID: act.ID, Input: in, AskedSeq: seq}
		if err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenant), func(ctx context.Context) error {
			return s.d.External.AskConfirmation(ctx, tenant, conf, s.d.Clock.Now())
		}); err != nil {
			return out, err
		}
		key := strconv.FormatInt(seq, 10)
		err = s.d.Attended.Ask(ctx, a.Name, conversation, st.AnsweredSeq, seq, q, domain.ConfirmChoices, "assistant:"+key)
		if errors.Is(err, ErrNotAttended) || errors.Is(err, ErrWindowClosed) {
			_ = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenant), func(ctx context.Context) error {
				return s.d.External.DecideConfirmation(ctx, tenant, conf.ID, domain.ConfirmCancelled, s.d.Clock.Now())
			})
			out.retry, out.closed = errors.Is(err, ErrNotAttended), errors.Is(err, ErrWindowClosed)
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out.asked = true
		return out, nil
	}
	var sealed map[uuid.UUID]domain.ExternalSealed
	if err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenant), func(ctx context.Context) error {
		sealed = map[uuid.UUID]domain.ExternalSealed{}
		for _, c := range calls {
			if c.Action < 1 || c.Action > len(a.External) {
				continue
			}
			id := a.External[c.Action-1].ID
			if _, ok := sealed[id]; ok {
				continue
			}
			_, sl, err := s.d.External.GetExternal(ctx, tenant, id)
			if err != nil {
				return err
			}
			sealed[id] = sl
		}
		return nil
	}); err != nil && !errors.Is(err, domain.ErrNotFound) {
		return out, err
	}
	for i, c := range calls {
		if i >= domain.MaxExternalCallsTurn {
			break
		}
		if c.Action < 1 || c.Action > len(a.External) {
			out.failures++
			continue
		}
		act := a.External[c.Action-1]
		in, err := act.CheckInput(c.Input)
		sl, found := sealed[act.ID]
		if err != nil || !found {
			out.failures++
			out.results = append(out.results, domain.ExternalResult{Name: act.Name, Failed: true})
			out.records = append(out.records, ActionRecord{Kind: domain.ActionExternal, Name: act.Name, Outcome: domain.OutcomeFailed})
			continue
		}
		key := domain.IdempotencyKey(conversation, seq*10+int64(i), act.ID)
		_, text, ok := s.callExternal(ctx, tenant, act, sl, in, ident, key)
		if !ok {
			out.failures++
			out.results = append(out.results, domain.ExternalResult{Name: act.Name, Failed: true})
			out.records = append(out.records, ActionRecord{Kind: domain.ActionExternal, Name: act.Name, Outcome: domain.OutcomeFailed})
			continue
		}
		out.results = append(out.results, domain.ExternalResult{Name: act.Name, Text: text})
		out.records = append(out.records, ActionRecord{Kind: domain.ActionExternal, Name: act.Name, Outcome: domain.OutcomeDone})
	}
	return out, nil
}
