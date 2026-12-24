package app

import (
	"context"
	"errors"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/webhooks/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Headers of a delivery (spec 0043 §5.6).
const (
	HeaderEvent     = "X-Omni-Event"
	HeaderDelivery  = "X-Omni-Delivery"
	HeaderSignature = "X-Omni-Signature"
)

// ErrorPaused is the error of a try left undone because its webhook is paused.
const ErrorPaused = "webhook_paused"

// prepared is a try ready to send: read in a transaction, sent after it.
type prepared struct {
	delivery domain.Delivery
	webhook  domain.Webhook
	request  Request
	skip     bool // nothing to do: another try already did it, or it is gone
	paused   bool
}

// Attempt is the work of one try (the webhooks.deliver job, and the Probar button): it reads
// the delivery, sends it with no transaction open, and records the answer. A failure queues
// the next try or, after the last one, leaves the delivery failed; three days of failures
// without a success pause the webhook.
func (s *Service) Attempt(ctx context.Context, j AttemptJob) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != j.TenantID {
		return domain.ErrJobTenantMismatch
	}
	var p prepared
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		p, err = s.prepare(ctx, j)
		return err
	}); err != nil {
		return err
	}
	if p.skip {
		return nil
	}
	now := s.now()
	var res Response
	if p.paused {
		res = Response{Error: ErrorPaused}
	} else {
		res = s.d.Sender.Send(ctx, p.request)
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		return s.record(ctx, j, p, res, now)
	})
}

func (s *Service) prepare(ctx context.Context, j AttemptJob) (prepared, error) {
	d, err := s.d.Repo.Delivery(ctx, j.DeliveryID)
	if errors.Is(err, domain.ErrNotFound) {
		return prepared{skip: true}, nil
	}
	if err != nil {
		return prepared{}, err
	}
	if d.Status != domain.DeliveryPending || d.Round != j.Round || d.Attempts != j.Attempt-1 {
		return prepared{skip: true}, nil
	}
	w, sec, err := s.d.Repo.Lock(ctx, d.WebhookID)
	if errors.Is(err, domain.ErrNotFound) {
		return prepared{skip: true}, nil
	}
	if err != nil {
		return prepared{}, err
	}
	p := prepared{delivery: d, webhook: w}
	if w.Status == domain.StatusPaused && d.Event != domain.EventTest {
		p.paused = true
		return p, nil
	}
	cur, err := s.d.Sealer.Open(sec.Current, aad(w.TenantID, w.ID), sec.KeyID)
	if err != nil {
		return prepared{}, err
	}
	secrets := []string{string(cur)}
	if sec.Prev != nil && sec.PrevUntil != nil && sec.PrevUntil.After(s.now()) {
		prev, err := s.d.Sealer.Open(sec.Prev, aad(w.TenantID, w.ID), sec.PrevKeyID)
		if err != nil {
			return prepared{}, err
		}
		secrets = append(secrets, string(prev))
	}
	p.request = Request{URL: w.URL, Body: d.Body, Headers: map[string]string{
		"Content-Type":  "application/json",
		HeaderEvent:     d.Event,
		HeaderDelivery:  d.ID.String(),
		HeaderSignature: domain.SignatureHeader(s.now(), d.Body, secrets...),
	}}
	return p, nil
}

func ptr[T any](v T) *T { return &v }

func (s *Service) record(ctx context.Context, j AttemptJob, p prepared, res Response, at time.Time) error {
	a := Attempt{DeliveryID: p.delivery.ID, Round: j.Round, Attempts: j.Attempt - 1, At: s.now()}
	if res.Code != 0 {
		a.Code = ptr(int32(res.Code)) //nolint:gosec // an HTTP status
	}
	if !p.paused {
		a.DurationMs = ptr(int32(res.Duration.Milliseconds())) //nolint:gosec // bounded by the timeout
	}
	ok := res.Error == "" && domain.Delivered(res.Code)
	test := p.delivery.Event == domain.EventTest
	var next time.Time
	more := false
	switch {
	case ok:
		a.Status, a.DeliveredAt = domain.DeliveryDelivered, ptr(a.At)
	default:
		code := res.Error
		if code == "" {
			code = "http_status"
		}
		a.Error = ptr(domain.ShortError(code))
		next, more = domain.NextAttempt(int(j.Attempt), a.At, test || p.paused)
		a.Status = domain.DeliveryFailed
		if more {
			a.Status, a.NextAt = domain.DeliveryPending, &next
		}
	}
	done, err := s.d.Repo.Record(ctx, a)
	if err != nil || !done {
		return err
	}
	result := "failed"
	switch {
	case ok:
		result = "delivered"
	case more:
		result = "retry"
	}
	deliveries.Add(ctx, 1, resultAttr(result))
	s.d.Logger.InfoContext(ctx, "webhook delivery tried", "tenant_id", j.TenantID, "webhook_id", p.webhook.ID,
		"delivery_id", p.delivery.ID, "attempt", j.Attempt, "code", res.Code, "error", res.Error, "duration_ms", res.Duration.Milliseconds())
	if more {
		if err := s.d.Enqueuer.EnqueueAttempt(ctx, AttemptJob{TenantID: j.TenantID, DeliveryID: p.delivery.ID, Round: j.Round, Attempt: j.Attempt + 1}, next); err != nil {
			return err
		}
	}
	if test || p.paused {
		return nil
	}
	// Locked again: another try may have changed when its failures started since prepare.
	w, _, err := s.d.Repo.Lock(ctx, p.webhook.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.track(ctx, w, ok, at)
}

// track keeps when the webhook's deliveries started failing and pauses it after
// domain.PauseAfter of failures without a success. The webhook row is locked.
func (s *Service) track(ctx context.Context, w domain.Webhook, ok bool, at time.Time) error {
	if ok {
		if w.FailingSince == nil {
			return nil
		}
		return s.d.Repo.SetFailingSince(ctx, w.ID, nil)
	}
	if w.FailingSince == nil {
		return s.d.Repo.SetFailingSince(ctx, w.ID, &at)
	}
	if at.Sub(*w.FailingSince) < domain.PauseAfter || w.Status != domain.StatusActive {
		return nil
	}
	if _, err := s.d.Repo.SetStatus(ctx, w.ID, domain.StatusPaused, &at, w.FailingSince, s.now()); err != nil {
		return err
	}
	paused.Add(ctx, 1)
	s.d.Logger.WarnContext(ctx, "webhook paused after three days of failures", "tenant_id", w.TenantID, "webhook_id", w.ID)
	if s.d.Alerts == nil {
		return nil
	}
	return s.d.Alerts.WebhookPausedTx(ctx, w.ID, w.Name)
}
