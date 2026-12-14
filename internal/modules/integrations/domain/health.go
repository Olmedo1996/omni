package domain

import (
	"context"
	"errors"
	"slices"
	"time"
)

// HealthState is the health of a connection (spec 0023 §5.1). The worst reason decides it.
type HealthState string

// The health states. Unknown: not evaluated yet.
const (
	HealthUnknown HealthState = "unknown"
	HealthOK      HealthState = "ok"
	HealthWarning HealthState = "warning"
	HealthProblem HealthState = "problem"
)

func (s HealthState) rank() int {
	switch s {
	case HealthProblem:
		return 3
	case HealthWarning:
		return 2
	case HealthOK:
		return 1
	}
	return 0
}

// Codes of the reasons (spec 0023 §7). They are fixed words, never the provider's text.
const (
	ReasonCredentialsInvalid = "credentials_invalid"
	ReasonTokenExpiring      = "token_expiring" //nolint:gosec // a reason code, not a token
	ReasonWebhookMoved       = "webhook_moved"
	ReasonDeliveryErrors     = "delivery_errors"
	ReasonPhoneRestricted    = "phone_restricted"
	ReasonQualityLow         = "quality_low"
	ReasonSilent             = "silent"
	ReasonReceiptsFailing    = "receipts_failing"
	ReasonReceiptsBacklog    = "receipts_backlog"
	ReasonCheckFailing       = "check_failing"
)

// severity of each reason.
var severity = map[string]HealthState{
	ReasonCredentialsInvalid: HealthProblem,
	ReasonWebhookMoved:       HealthProblem,
	ReasonPhoneRestricted:    HealthProblem,
	ReasonReceiptsFailing:    HealthProblem,
	ReasonTokenExpiring:      HealthWarning,
	ReasonDeliveryErrors:     HealthWarning,
	ReasonQualityLow:         HealthWarning,
	ReasonSilent:             HealthWarning,
	ReasonReceiptsBacklog:    HealthWarning,
	ReasonCheckFailing:       HealthWarning,
}

// ReasonCodes lists every reason code, in the order a response lists them.
func ReasonCodes() []string {
	return []string{
		ReasonCredentialsInvalid, ReasonWebhookMoved, ReasonPhoneRestricted, ReasonReceiptsFailing,
		ReasonTokenExpiring, ReasonDeliveryErrors, ReasonQualityLow, ReasonSilent, ReasonReceiptsBacklog,
		ReasonCheckFailing,
	}
}

// Reason is one active reason and since when it is active.
type Reason struct {
	Code  string    `json:"code"`
	Since time.Time `json:"since"`
}

// Windows of the rules (spec 0023 §5.1).
const (
	// TokenExpiryWarning: a token that expires sooner is a warning.
	TokenExpiryWarning = 5 * 24 * time.Hour
	// DeliveryErrorWindow: a delivery error of the provider this recent is a warning.
	DeliveryErrorWindow = 6 * time.Hour
	// UnknownStreakWarning: this many checks in a row without an answer is a warning.
	UnknownStreakWarning = 3
	// MaxSilenceHours bounds the silence threshold of an inbox.
	MaxSilenceHours = 168
)

// HealthReport is what a provider says of an account when checked. The flags are neutral:
// the provider maps its own words to them, so the core never knows a provider's vocabulary
// (ADR-0007). Details are values to show, bounded by SanitizeDetails before they are stored.
type HealthReport struct {
	// Restricted: the account is blocked, restricted, disconnected or deleted at the provider.
	Restricted bool `json:"restricted,omitempty"`
	// QualityLow: the provider rates the account's quality as medium or low.
	QualityLow bool `json:"quality_low,omitempty"`
	// WebhookMoved: the webhook registered at the provider is not omni's URL.
	WebhookMoved bool `json:"webhook_moved,omitempty"`
	// DeliveryErrorAt is when the provider last failed to deliver to the webhook.
	DeliveryErrorAt *time.Time `json:"delivery_error_at,omitempty"`
	// TokenExpiresAt is when the access token expires (nil: it does not, or unknown).
	TokenExpiresAt *time.Time `json:"token_expires_at,omitempty"`
	// Details are values to show: a number's status, a quality rating, pending updates.
	Details map[string]string `json:"-"`
}

// HealthChecker is implemented by a provider that can tell how an account is doing. It
// uses the network and is never called inside a database transaction. webhookURL is omni's
// URL for the connection, to compare with what the provider has. It returns ErrRejected
// when the credentials no longer work, ErrUnavailable (or a *RetryAfterError) when the
// provider did not answer, or another error.
type HealthChecker interface {
	CheckHealth(ctx context.Context, a Account, webhookURL string) (HealthReport, error)
}

// RetryAfterError is a provider that asked to wait (a 429). It is ErrUnavailable for
// errors.Is.
type RetryAfterError struct{ After time.Duration }

func (e *RetryAfterError) Error() string { return ErrUnavailable.Error() + " (retry later)" }

// Is makes a RetryAfterError match ErrUnavailable.
func (e *RetryAfterError) Is(target error) bool { return target == ErrUnavailable }

// RetryAfter returns how long a provider asked to wait, 0 when it did not.
func RetryAfter(err error) time.Duration {
	var ra *RetryAfterError
	if errors.As(err, &ra) && ra.After > 0 {
		return ra.After
	}
	return 0
}

// Limits of the details of a report.
const (
	MaxHealthDetails   = 12
	MaxHealthDetailLen = 64
)

// SanitizeDetails keeps the details that are safe to store and show: valid keys, short
// non-empty values, at most MaxHealthDetails of them (by key order). A provider cannot use
// them to smuggle a token or a long text into the database.
func SanitizeDetails(in map[string]string) map[string]string {
	keys := make([]string, 0, len(in))
	for k, v := range in {
		if fieldKey.MatchString(k) && v != "" && len(v) <= MaxHealthDetailLen {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	if len(keys) > MaxHealthDetails {
		keys = keys[:MaxHealthDetails]
	}
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		out[k] = in[k]
	}
	return out
}

// ReceiptSignals are the receipts of a connection, from the diagnostics of spec 0017.
type ReceiptSignals struct {
	// Failed receipts in the diagnostics window, and pending ones older than 15 minutes.
	Failed, StalePending int64
	// LastReceivedAt is the last receipt ever (nil: never received anything).
	LastReceivedAt *time.Time
}

// HealthInput is what an evaluation looks at.
type HealthInput struct {
	Now                time.Time
	CredentialsInvalid bool
	// Report is the last answer of the provider (nil: none yet).
	Report        *HealthReport
	UnknownStreak int
	Receipts      ReceiptSignals
	// SilenceHours is the silence threshold of the inbox (nil: no silence alert).
	SilenceHours *int
	// Previous reasons keep their Since when they are still active.
	Previous []Reason
}

// EvaluateHealth returns the state and the active reasons, in the order of ReasonCodes.
func EvaluateHealth(in HealthInput) (HealthState, []Reason) {
	active := map[string]bool{
		ReasonCredentialsInvalid: in.CredentialsInvalid,
		ReasonReceiptsFailing:    in.Receipts.Failed > 0,
		ReasonReceiptsBacklog:    in.Receipts.StalePending > 0,
		ReasonCheckFailing:       in.UnknownStreak >= UnknownStreakWarning,
	}
	if r := in.Report; r != nil {
		active[ReasonPhoneRestricted] = r.Restricted
		active[ReasonQualityLow] = r.QualityLow
		active[ReasonWebhookMoved] = r.WebhookMoved
		active[ReasonDeliveryErrors] = r.DeliveryErrorAt != nil && !r.DeliveryErrorAt.Before(in.Now.Add(-DeliveryErrorWindow))
		active[ReasonTokenExpiring] = r.TokenExpiresAt != nil && r.TokenExpiresAt.Before(in.Now.Add(TokenExpiryWarning))
	}
	if h := in.SilenceHours; h != nil && *h > 0 && in.Receipts.LastReceivedAt != nil {
		active[ReasonSilent] = in.Receipts.LastReceivedAt.Before(in.Now.Add(-time.Duration(*h) * time.Hour))
	}
	since := make(map[string]time.Time, len(in.Previous))
	for _, p := range in.Previous {
		since[p.Code] = p.Since
	}
	state := HealthOK
	var reasons []Reason
	for _, code := range ReasonCodes() {
		if !active[code] {
			continue
		}
		s, ok := since[code]
		if !ok || s.IsZero() {
			s = in.Now
		}
		reasons = append(reasons, Reason{Code: code, Since: s})
		if severity[code].rank() > state.rank() {
			state = severity[code]
		}
	}
	return state, reasons
}

// HealthEmail is the email a change of state sends to the administrators.
type HealthEmail string

// The emails of a change (spec 0023 §15 P3: only to problem and back to ok).
const (
	HealthEmailNone      HealthEmail = ""
	HealthEmailProblem   HealthEmail = "problem"
	HealthEmailRecovered HealthEmail = "recovered"
)

// HealthAlert is what a new state means for the alerts, given what was announced before.
type HealthAlert struct {
	// Notify: the state changed since the last announcement (realtime and the dot).
	Notify bool
	Email  HealthEmail
	// AlertedProblem is the value to store for the next evaluation.
	AlertedProblem bool
}

// DecideAlert says what to announce for state, after notified (the last announced state,
// "" if none) and alertedProblem (an email about a problem went out without a recovery
// email). Repeating a state announces nothing.
func DecideAlert(notified HealthState, alertedProblem bool, state HealthState) HealthAlert {
	a := HealthAlert{AlertedProblem: alertedProblem}
	if state == HealthUnknown {
		return a
	}
	a.Notify = state != notified
	switch {
	case state == HealthProblem && !alertedProblem:
		a.Email, a.AlertedProblem = HealthEmailProblem, true
	case state == HealthOK && alertedProblem:
		a.Email, a.AlertedProblem = HealthEmailRecovered, false
	}
	return a
}

// Schedule of the provider checks (spec 0023 §15 P1).
const (
	// CheckEvery is the time between two provider checks of a connection.
	CheckEvery = 6 * time.Hour
	// CheckClaimTTL: a claim older than this is taken over (a worker died mid-check).
	CheckClaimTTL = 5 * time.Minute
	// CheckNowEvery bounds "check now" per connection.
	CheckNowEvery = time.Minute
	firstRetry    = 15 * time.Minute
)

// NextCheck returns when to ask the provider again after an answer (unknown=false) or a
// check without answer (unknown=true, with the streak so far and the wait it asked for).
func NextCheck(now time.Time, unknown bool, streak int, retryAfter time.Duration) time.Time {
	if !unknown {
		return now.Add(CheckEvery)
	}
	wait := firstRetry
	for i := 1; i < streak && wait < CheckEvery; i++ {
		wait *= 2
	}
	wait = max(min(wait, CheckEvery), retryAfter)
	return now.Add(wait)
}

// ErrCheckTooSoon means "check now" was asked less than CheckNowEvery ago.
var ErrCheckTooSoon = errors.New("integrations: a check was asked less than a minute ago")

// ErrStaleConnection means the connection changed since it was read (two rotations).
var ErrStaleConnection = errors.New("integrations: the connection changed meanwhile")

// WebhookTokenGrace is how long the previous webhook token keeps working (spec 0023 §15 P4).
const WebhookTokenGrace = 24 * time.Hour
