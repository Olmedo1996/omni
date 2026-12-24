package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

var (
	healthChecks, _ = meter.Int64Counter("omni.connection.health_checks",
		metric.WithDescription("Health checks of connections by provider and result (ok|rejected|unavailable|skipped)."))
	healthAlerts, _ = meter.Int64Counter("omni.connection.health_alerts",
		metric.WithDescription("Changes of the health of connections announced, by state and email (none|problem|recovered)."))
)

// ErrJobTenantMismatch means the company of a job's metadata is not the one of its args;
// the job is cancelled without retries.
var ErrJobTenantMismatch = errors.New("integrations: job tenant does not match its args")

// ErrCheckBusy means another check of the connection holds the claim: a check that was
// asked waits for it, the others leave the work to it.
var ErrCheckBusy = errors.New("integrations: another check of the connection is running")

// ErrCheckAgain means a check was asked while this one ran ("check now", new credentials):
// the job runs once more instead of leaving that check to the hourly scheduler.
var ErrCheckAgain = errors.New("integrations: a check was asked while one ran")

// HealthRow is the stored health of a connection, as a check claims it.
type HealthRow struct {
	State   domain.HealthState
	Reasons []domain.Reason
	// Report is the last answer of the provider (nil: none yet), with its Details.
	Report         *domain.HealthReport
	CheckedAt      *time.Time
	Claimed        time.Time
	NextCheckAt    time.Time
	UnknownStreak  int
	Notified       domain.HealthState
	AlertedProblem bool
}

// HealthSave is the result of a check, saved only if the claim is still the check's.
type HealthSave struct {
	TenantID, ConnectionID uuid.UUID
	Claimed                time.Time
	State                  domain.HealthState
	Reasons                []domain.Reason
	Report                 *domain.HealthReport
	CheckedAt              *time.Time
	NextCheckAt            time.Time
	// ReadNextCheckAt is next_check_at as the claim read it: a newer value is a check asked
	// meanwhile, which the save keeps.
	ReadNextCheckAt time.Time
	UnknownStreak   int
	Notified        domain.HealthState
	AlertedProblem  bool
	Now             time.Time
}

// StoredHealth is the health of a connection as the API shows it.
type StoredHealth struct {
	State            domain.HealthState
	Reasons          []domain.Reason
	Details          map[string]string
	CheckedAt        *time.Time
	EvaluatedAt      *time.Time
	NextCheckAt      *time.Time
	CheckRequestedAt *time.Time
	Checking         bool
}

// Rotation is a new webhook token for an active connection; the blobs are sealed already.
type Rotation struct {
	ID, TenantID         uuid.UUID
	CurrentHash, NewHash []byte
	WebhookTokenEnc      []byte
	CredentialsEnc       []byte
	KeyID                int16
	PreviousUntil, Now   time.Time
}

// StaleSealed are the blobs of a connection sealed with another key than the active one.
type StaleSealed struct {
	ID              uuid.UUID
	CredentialsEnc  []byte
	WebhookTokenEnc []byte
	KeyID           int16
	Version         int32
}

// Reseal is a connection sealed again with the active key.
type Reseal struct {
	ID, TenantID    uuid.UUID
	CredentialsEnc  []byte
	WebhookTokenEnc []byte
	KeyID, OldKeyID int16
	Version         int32
	Now             time.Time
}

// HealthRepository is the persistence of spec 0023: the health of connections, the
// rotation of the webhook token and the re-encryption. Every method runs in the
// transaction of ctx (one company, except TenantIDs).
type HealthRepository interface {
	// TenantIDs lists the companies (tx.WithoutTenant).
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
	// ClaimCheck takes the check of a connection; false when another holds a claim newer
	// than staleBefore.
	ClaimCheck(ctx context.Context, tenant, id uuid.UUID, now, staleBefore time.Time) (HealthRow, bool, error)
	// SaveHealth stores a result; saved is false when the claim was taken over meanwhile,
	// again is true when a check was asked while this one ran.
	SaveHealth(ctx context.Context, h HealthSave) (saved, again bool, err error)
	ReleaseClaim(ctx context.Context, tenant, id uuid.UUID, claimed time.Time) error
	// GetHealth returns domain.ErrNotFound when the connection has no health yet.
	GetHealth(ctx context.Context, tenant, id uuid.UUID) (StoredHealth, error)
	HealthStates(ctx context.Context, tenant uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]domain.HealthState, error)
	// RequestCheck makes the next check ask the provider; false when asked after askedBefore.
	RequestCheck(ctx context.Context, tenant, id uuid.UUID, now, askedBefore time.Time) (bool, error)
	QueueCheck(ctx context.Context, tenant, id uuid.UUID, now time.Time) error
	DueConnections(ctx context.Context, tenant uuid.UUID, now, evaluatedBefore time.Time, limit int32) ([]uuid.UUID, error)
	// RotateWebhookToken returns false when the token changed since it was read.
	RotateWebhookToken(ctx context.Context, r Rotation) (bool, error)
	// ClearPreviousToken ends the previous token: every one (all) or only an expired one.
	ClearPreviousToken(ctx context.Context, tenant, id uuid.UUID, now time.Time, all bool) (bool, error)
	PreviousTokenUntil(ctx context.Context, tenant, id uuid.UUID) (*time.Time, error)
	// StaleKeyConnections locks (SKIP LOCKED) active connections sealed with another key.
	StaleKeyConnections(ctx context.Context, tenant uuid.UUID, current int16, limit int32) ([]StaleSealed, error)
	Reseal(ctx context.Context, r Reseal) (bool, error)
}

// Signals are what an evaluation needs of inboxes and channels for a connection.
type Signals struct {
	InboxID      uuid.UUID
	InboxName    string
	SilenceHours *int
	Receipts     domain.ReceiptSignals
}

// HealthSignals reads the Signals of a connection in the transaction of ctx (bootstrap
// adapts inboxes and channels). domain.ErrNotFound: no inbox uses the connection.
type HealthSignals interface {
	Signals(ctx context.Context, connection uuid.UUID) (Signals, error)
}

// Alert is a change of the health of a connection to announce.
type Alert struct {
	ConnectionID, InboxID uuid.UUID
	InboxName             string
	State                 domain.HealthState
	// Notify: realtime event to the members of the inbox.
	Notify bool
	// Email to the administrators (none, problem or recovered).
	Email   domain.HealthEmail
	Reasons []string
}

// HealthAlerts announces a change in the transaction of ctx: the realtime event and the
// email jobs commit with the change (bootstrap adapts realtime and tenancy).
type HealthAlerts interface {
	HealthChangedTx(ctx context.Context, a Alert) error
}

// HealthJobs enqueues the check of a connection in the transaction of ctx. asked is when a
// check was asked ("check now", new credentials, a new webhook): such a job is its own,
// never taken for one already running; zero for the scheduler's.
type HealthJobs interface {
	EnqueueHealthCheck(ctx context.Context, tenant, connection uuid.UUID, asked time.Time) error
}

// HealthDeps are the ports of spec 0023, wired after the modules they adapt exist.
type HealthDeps struct {
	Signals HealthSignals
	Alerts  HealthAlerts
	Jobs    HealthJobs
}

// UseHealth wires the ports of the health checks. Call it while the application starts.
func (s *Service) UseHealth(h HealthDeps) { s.health = h }

func (s *Service) healthReady() bool {
	return s.d.Health != nil && s.health.Signals != nil && s.health.Alerts != nil && s.health.Jobs != nil
}

// Limits of the scheduler (spec 0023 §4).
const (
	// EvaluateEvery is how often the local signals (receipts, silence) are evaluated again.
	EvaluateEvery = 50 * time.Minute
	scheduleBatch = 500
	reencryptLot  = 100
)

// CheckConnection is the work of the integrations.check_connection job (spec 0023 §4): it
// claims the check, asks the provider when its check is due (outside any transaction),
// then evaluates and saves the health and announces a change, in one transaction.
func (s *Service) CheckConnection(ctx context.Context, tenant, id uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return ErrJobTenantMismatch
	}
	if !s.healthReady() {
		return domain.ErrUnavailable
	}
	now := s.now()
	var (
		row     HealthRow
		claimed bool
		conn    domain.Connection
		acct    domain.Account
		url     string
		checker domain.HealthChecker
		version int32
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, tenant, id)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return nil
		case err != nil:
			return err
		case !c.Active():
			return nil
		}
		row, claimed, err = s.d.Health.ClaimCheck(ctx, tenant, id, now, now.Add(-domain.CheckClaimTTL))
		if err != nil {
			return err
		}
		if !claimed {
			return ErrCheckBusy
		}
		conn = c
		// A check asked by another request can commit with a time later than now, taken
		// before this transaction began: compare with a time taken after the claim read it.
		if row.NextCheckAt.After(s.now()) || c.CredentialsState != domain.CredentialsOK {
			return nil
		}
		p, ok := s.d.Registry.Lookup(c.Provider)
		if !ok {
			return nil
		}
		hc, ok := p.(domain.HealthChecker)
		if !ok {
			return nil
		}
		sealed, err := s.d.Repo.Sealed(ctx, tenant, id)
		if err != nil {
			return err
		}
		creds, err := s.open(tenant, id, sealed)
		if err != nil {
			return err
		}
		token, err := s.d.Keyring.Open(sealed.WebhookTokenEnc, credcrypt.AAD(tenant, id, purposeWebhook), sealed.KeyID)
		if err != nil {
			return errors.New("integrations: cannot open the webhook token: " + errorKind(err))
		}
		acct = domain.Account{ExternalID: c.ExternalID, Config: c.Config, Credentials: creds, ConnectionID: id}
		url, checker, version = s.WebhookURL(c.Provider, string(token)), hc, sealed.Version
		return nil
	})
	if err != nil || !claimed {
		return err // a missing or inactive connection has nothing to check
	}

	due := !row.NextCheckAt.After(now)
	var (
		report   *domain.HealthReport
		rejected bool
		unknown  bool
		retry    time.Duration
	)
	if checker != nil {
		cctx, cancel := context.WithTimeout(ctx, VerifyTimeout)
		r, cerr := checker.CheckHealth(cctx, acct, url)
		cancel()
		result := "ok"
		switch {
		case cerr == nil:
			r.Details = domain.SanitizeDetails(r.Details)
			report = &r
		case errors.Is(cerr, domain.ErrRejected):
			rejected, result = true, "rejected"
		default:
			unknown, result, retry = true, "unavailable", domain.RetryAfter(cerr)
		}
		healthChecks.Add(ctx, 1, metric.WithAttributes(attribute.String("provider", conn.Provider), attribute.String("result", result)))
	} else if due {
		healthChecks.Add(ctx, 1, metric.WithAttributes(attribute.String("provider", conn.Provider), attribute.String("result", "skipped")))
	}

	var (
		alert *Alert
		again bool
	)
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if rejected {
			if _, err := s.d.Repo.MarkCredentialsInvalid(ctx, tenant, id, version, now); err != nil {
				return err
			}
		}
		c, err := s.d.Repo.Get(ctx, tenant, id)
		if err != nil {
			return err
		}
		sig, err := s.health.Signals.Signals(ctx, id)
		hasInbox := true
		switch {
		case errors.Is(err, domain.ErrNotFound):
			hasInbox = false
		case err != nil:
			return err
		}
		save := HealthSave{
			TenantID: tenant, ConnectionID: id, Claimed: row.Claimed, Report: row.Report, CheckedAt: row.CheckedAt,
			NextCheckAt: row.NextCheckAt, ReadNextCheckAt: row.NextCheckAt, UnknownStreak: row.UnknownStreak, Notified: row.Notified,
			AlertedProblem: row.AlertedProblem, Now: now,
		}
		switch {
		case checker != nil:
			if unknown {
				save.UnknownStreak++
			} else {
				save.UnknownStreak = 0
				save.CheckedAt = &now
			}
			if report != nil {
				save.Report = report
			}
			save.NextCheckAt = domain.NextCheck(now, unknown, save.UnknownStreak, retry)
		case due:
			// Nothing to ask (invalid credentials, no checker): look again later.
			save.NextCheckAt = now.Add(domain.CheckEvery)
		}
		save.State, save.Reasons = domain.EvaluateHealth(domain.HealthInput{
			Now: now, CredentialsInvalid: c.CredentialsState == domain.CredentialsInvalid, Report: save.Report,
			UnknownStreak: save.UnknownStreak, Receipts: sig.Receipts, SilenceHours: sig.SilenceHours, Previous: row.Reasons,
		})
		if hasInbox {
			a := domain.DecideAlert(row.Notified, row.AlertedProblem, save.State)
			save.AlertedProblem = a.AlertedProblem
			if a.Notify {
				save.Notified = save.State
			}
			if a.Notify || a.Email != domain.HealthEmailNone {
				codes := make([]string, len(save.Reasons))
				for i, r := range save.Reasons {
					codes[i] = r.Code
				}
				alert = &Alert{
					ConnectionID: id, InboxID: sig.InboxID, InboxName: sig.InboxName, State: save.State,
					Notify: a.Notify, Email: a.Email, Reasons: codes,
				}
			}
		}
		ok, more, err := s.d.Health.SaveHealth(ctx, save)
		if err != nil || !ok {
			alert = nil
			return err
		}
		again = more
		if _, err := s.d.Health.ClearPreviousToken(ctx, tenant, id, now, false); err != nil {
			return err
		}
		if alert != nil {
			return s.health.Alerts.HealthChangedTx(ctx, *alert)
		}
		return nil
	})
	if err != nil {
		s.release(ctx, tenant, id, row.Claimed)
		return err
	}
	if alert != nil {
		healthAlerts.Add(ctx, 1, metric.WithAttributes(attribute.String("state", string(alert.State)),
			attribute.String("email", emailLabel(alert.Email))))
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "integrations event", slog.String("event", "connection.health_changed"),
			slog.String("state", string(alert.State)), slog.String("email", emailLabel(alert.Email)),
			slog.String("tenant_id", tenant.String()), slog.String("connection_id", id.String()),
			slog.String("provider", conn.Provider))
	}
	if again {
		return ErrCheckAgain
	}
	return nil
}

func emailLabel(e domain.HealthEmail) string {
	if e == domain.HealthEmailNone {
		return "none"
	}
	return string(e)
}

// release gives the claim back after a failed save, so the retry does not wait for it.
func (s *Service) release(ctx context.Context, tenant, id uuid.UUID, claimed time.Time) {
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		return s.d.Health.ReleaseClaim(ctx, tenant, id, claimed)
	})
	if err != nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "integrations: cannot release a health claim",
			slog.String("tenant_id", tenant.String()), slog.String("connection_id", id.String()))
	}
}

// ScheduleHealthChecks is the work of the hourly integrations.schedule_health_checks job:
// it enqueues the check of every active connection whose evaluation is old or whose
// provider check is due, company by company. It returns how many it enqueued.
func (s *Service) ScheduleHealthChecks(ctx context.Context) (int, error) {
	if !s.healthReady() {
		return 0, domain.ErrUnavailable
	}
	tenants, err := s.tenants(ctx, "integrations.schedule_health_checks.tenants")
	if err != nil {
		return 0, err
	}
	now := s.now()
	total := 0
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			ids, err := s.d.Health.DueConnections(ctx, t, now, now.Add(-EvaluateEvery), scheduleBatch)
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := s.health.Jobs.EnqueueHealthCheck(ctx, t, id, time.Time{}); err != nil {
					return err
				}
			}
			total += len(ids)
			return nil
		})
		if err != nil {
			return total, fmt.Errorf("integrations: schedule health checks: %w", err)
		}
	}
	return total, nil
}

func (s *Service) tenants(ctx context.Context, name string) ([]uuid.UUID, error) {
	var out []uuid.UUID
	err := s.d.Tx.WithoutTenant(ctx, name, func(ctx context.Context) error {
		var err error
		out, err = s.d.Health.TenantIDs(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("integrations: list companies: %w", err)
	}
	return out, nil
}

// HealthView is the health of a connection for the API.
type HealthView struct {
	StoredHealth
	Receipts domain.ReceiptSignals
}

// Health returns the stored health of a connection of the company, in the transaction of
// ctx. A connection never evaluated is HealthUnknown. The caller checks the permission.
func (s *Service) Health(ctx context.Context, id uuid.UUID) (HealthView, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return HealthView{}, ptenancy.ErrNoTenant
	}
	if !s.healthReady() {
		return HealthView{}, domain.ErrUnavailable
	}
	if _, err := s.d.Repo.Get(ctx, tenant, id); err != nil {
		return HealthView{}, err
	}
	h, err := s.d.Health.GetHealth(ctx, tenant, id)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		h = StoredHealth{State: domain.HealthUnknown}
	case err != nil:
		return HealthView{}, err
	}
	sig, err := s.health.Signals.Signals(ctx, id)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return HealthView{}, err
	}
	return HealthView{StoredHealth: h, Receipts: sig.Receipts}, nil
}

// HealthStates returns the state of each connection of ids that has one (spec 0023 §7:
// the list of inboxes), in the transaction of ctx.
func (s *Service) HealthStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.HealthState, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	if s.d.Health == nil || len(ids) == 0 {
		return map[uuid.UUID]domain.HealthState{}, nil
	}
	return s.d.Health.HealthStates(ctx, tenant, ids)
}

// CheckTooSoonError is a "check now" asked less than a minute after the previous one.
type CheckTooSoonError struct{ RetryAfter time.Duration }

func (e *CheckTooSoonError) Error() string { return domain.ErrCheckTooSoon.Error() }

// Unwrap lets errors.Is(err, domain.ErrCheckTooSoon) match.
func (e *CheckTooSoonError) Unwrap() error { return domain.ErrCheckTooSoon }

// RequestCheckTx makes the next check of an active connection ask the provider and
// enqueues it, in the transaction of ctx ("Comprobar ahora"). At most once a minute per
// connection: a *CheckTooSoonError says how long to wait.
func (s *Service) RequestCheckTx(ctx context.Context, id uuid.UUID) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	if !s.healthReady() {
		return domain.ErrUnavailable
	}
	c, err := s.d.Repo.Get(ctx, tenant, id)
	if err != nil {
		return err
	}
	if !c.Active() {
		return domain.ErrNotActive
	}
	now := s.now()
	ok, err = s.d.Health.RequestCheck(ctx, tenant, id, now, now.Add(-domain.CheckNowEvery))
	if err != nil {
		return err
	}
	if !ok {
		wait := domain.CheckNowEvery
		if h, err := s.d.Health.GetHealth(ctx, tenant, id); err == nil && h.CheckRequestedAt != nil {
			wait = max(h.CheckRequestedAt.Add(domain.CheckNowEvery).Sub(now), time.Second)
		}
		return &CheckTooSoonError{RetryAfter: wait.Round(time.Second)}
	}
	return s.health.Jobs.EnqueueHealthCheck(ctx, tenant, id, now)
}

// queueCheckTx makes the next check ask the provider, without the limit of "check now":
// new credentials or a new webhook registration (spec 0023 §4). Without the health ports
// it does nothing.
func (s *Service) queueCheckTx(ctx context.Context, tenant, id uuid.UUID) error {
	if !s.healthReady() {
		return nil
	}
	now := s.now()
	if err := s.d.Health.QueueCheck(ctx, tenant, id, now); err != nil {
		return err
	}
	return s.health.Jobs.EnqueueHealthCheck(ctx, tenant, id, now)
}

// Rotated is the result of a rotation of the webhook token.
type Rotated struct {
	WebhookURL         string
	VerifyToken        string
	PreviousValidUntil time.Time
	Connection         domain.Connection
}

// RotateWebhookTokenTx gives an active connection a new webhook token, in the transaction of
// ctx (spec 0023 §4). The previous token keeps working for domain.WebhookTokenGrace, or until
// the first webhook with the new one. Both blobs are sealed again with the active key, and
// the webhook registration goes back to pending, so a provider whose webhook omni registers
// gets the new URL after the commit (the caller registers it). Errors: domain.ErrNotFound,
// domain.ErrNotActive, domain.ErrStaleConnection (another rotation won).
func (s *Service) RotateWebhookTokenTx(ctx context.Context, id uuid.UUID) (Rotated, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return Rotated{}, ptenancy.ErrNoTenant
	}
	if s.d.Health == nil {
		return Rotated{}, domain.ErrUnavailable
	}
	c, err := s.d.Repo.Get(ctx, tenant, id)
	if err != nil {
		return Rotated{}, err
	}
	if !c.Active() {
		return Rotated{}, domain.ErrNotActive
	}
	sealed, err := s.d.Repo.Sealed(ctx, tenant, id)
	if err != nil {
		return Rotated{}, err
	}
	old, err := s.d.Keyring.Open(sealed.WebhookTokenEnc, credcrypt.AAD(tenant, id, purposeWebhook), sealed.KeyID)
	if err != nil {
		return Rotated{}, errors.New("integrations: cannot open the webhook token: " + errorKind(err))
	}
	creds, err := s.d.Keyring.Open(sealed.CredentialsEnc, credcrypt.AAD(tenant, id, purposeCredentials), sealed.KeyID)
	if err != nil {
		return Rotated{}, errors.New("integrations: cannot open the credentials: " + errorKind(err))
	}
	raw := make([]byte, 32)
	if _, err := s.d.Random.Read(raw); err != nil {
		return Rotated{}, errors.New("integrations: no randomness")
	}
	token, err := domain.NewToken(tenant, raw)
	if err != nil {
		return Rotated{}, err
	}
	tokEnc, keyID, err := s.d.Keyring.Seal([]byte(token), credcrypt.AAD(tenant, id, purposeWebhook))
	if err != nil {
		return Rotated{}, fmt.Errorf("integrations: %w", err)
	}
	credEnc, credKey, err := s.d.Keyring.Seal(creds, credcrypt.AAD(tenant, id, purposeCredentials))
	if err != nil || credKey != keyID {
		return Rotated{}, errors.New("integrations: cannot seal the credentials again")
	}
	now := s.now()
	until := now.Add(domain.WebhookTokenGrace)
	ok, err = s.d.Health.RotateWebhookToken(ctx, Rotation{
		ID: id, TenantID: tenant, CurrentHash: domain.HashToken(string(old)), NewHash: domain.HashToken(token),
		WebhookTokenEnc: tokEnc, CredentialsEnc: credEnc, KeyID: keyID, PreviousUntil: until, Now: now,
	})
	switch {
	case err != nil:
		return Rotated{}, err
	case !ok:
		return Rotated{}, domain.ErrStaleConnection
	}
	s.event(ctx, "connection.webhook_token_rotated", "ok", tenant, id, c.Provider)
	out := Rotated{WebhookURL: s.WebhookURL(c.Provider, token), PreviousValidUntil: until, Connection: c}
	if s.d.Registry.Capabilities(c.Provider).WebhookVerification {
		out.VerifyToken = token
	}
	out.Connection.CredentialsVersion++
	out.Connection.Webhook = domain.WebhookRegistration{State: domain.WebhookPending}
	return out, nil
}

// Reencrypt seals again, with the active key of the keyring, the credentials and webhook
// tokens of every connection sealed with another key (spec 0023 §4), in batches of short
// transactions with FOR UPDATE SKIP LOCKED. A row that cannot be opened is logged and left.
// It returns how many rows it sealed again.
func (s *Service) Reencrypt(ctx context.Context) (int, error) {
	if s.d.Health == nil || s.d.Keyring == nil {
		return 0, domain.ErrUnavailable
	}
	tenants, err := s.tenants(ctx, "integrations.reencrypt_credentials.tenants")
	if err != nil {
		return 0, err
	}
	current := s.d.Keyring.CurrentID()
	total := 0
	for _, t := range tenants {
		for {
			var done, seen int
			err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
				rows, err := s.d.Health.StaleKeyConnections(ctx, t, current, reencryptLot)
				if err != nil {
					return err
				}
				seen = len(rows)
				for _, r := range rows {
					ok, err := s.reseal(ctx, t, r)
					if err != nil {
						return err
					}
					if ok {
						done++
					}
				}
				return nil
			})
			if err != nil {
				return total, fmt.Errorf("integrations: re-encrypt: %w", err)
			}
			total += done
			// A short batch is the last one; a batch with no progress has only rows that
			// cannot be opened, which the next pass would return again.
			if seen < reencryptLot || done == 0 {
				break
			}
		}
	}
	if total > 0 {
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "integrations event", slog.String("event", "credentials.reencrypted"),
			slog.Int("rows", total), slog.Int("key_id", int(current)))
	}
	return total, nil
}

func (s *Service) reseal(ctx context.Context, tenant uuid.UUID, r StaleSealed) (bool, error) {
	credAAD := credcrypt.AAD(tenant, r.ID, purposeCredentials)
	tokAAD := credcrypt.AAD(tenant, r.ID, purposeWebhook)
	creds, err := s.d.Keyring.Open(r.CredentialsEnc, credAAD, r.KeyID)
	if err == nil {
		var tok []byte
		if tok, err = s.d.Keyring.Open(r.WebhookTokenEnc, tokAAD, r.KeyID); err == nil {
			credEnc, k1, err1 := s.d.Keyring.Seal(creds, credAAD)
			tokEnc, k2, err2 := s.d.Keyring.Seal(tok, tokAAD)
			if err1 != nil || err2 != nil || k1 != k2 {
				return false, errors.New("integrations: cannot seal again")
			}
			return s.d.Health.Reseal(ctx, Reseal{
				ID: r.ID, TenantID: tenant, CredentialsEnc: credEnc, WebhookTokenEnc: tokEnc, KeyID: k1,
				OldKeyID: r.KeyID, Version: r.Version, Now: s.now(),
			})
		}
	}
	s.d.Logger.LogAttrs(ctx, slog.LevelError, "integrations: cannot re-encrypt a connection",
		slog.String("tenant_id", tenant.String()), slog.String("connection_id", r.ID.String()),
		slog.Int("key_id", int(r.KeyID)), slog.String("reason", errorKind(err)))
	return false, nil
}

// PreviousTokenUntil returns until when the previous webhook token of a connection of the
// company keeps working (nil: there is none), in the transaction of ctx.
func (s *Service) PreviousTokenUntil(ctx context.Context, id uuid.UUID) (*time.Time, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	if s.d.Health == nil {
		return nil, nil
	}
	until, err := s.d.Health.PreviousTokenUntil(ctx, tenant, id)
	if err != nil || until == nil || !until.After(s.now()) {
		return nil, err
	}
	return until, nil
}
