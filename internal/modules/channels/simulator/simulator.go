// Package simulator is the fake channel of ADR-0025: a provider that is registered like
// any other, plus a Sender that posts signed webhooks to omni and can inject duplicates,
// reordering, delays and faults. It is used by tests, demos and the load test. Only
// bootstrap imports it, and never in production (SIMULATOR_ENABLED).
package simulator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// Key is the provider key.
const Key = "simulator"

// MinSecretLen is the shortest accepted signing secret.
const MinSecretLen = 16

// MaxEvents bounds one webhook body.
const MaxEvents = 100

var account = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// Provider is the simulator as an integrations.Provider.
type Provider struct{}

var _ integrations.Provider = Provider{}

// New returns the provider.
func New() Provider { return Provider{} }

// Register adds the simulator to m.
func Register(m *integrations.Module) error { return m.Register(New()) }

// Key implements integrations.Provider.
func (Provider) Key() string { return Key }

// Capabilities implements integrations.Capable: the simulated contact reacts and sees
// the company's reactions (spec 0045), so demos and tests cover them without Meta.
func (Provider) Capabilities() integrations.Capabilities {
	return integrations.Capabilities{Reactions: true, Edit: true, Delete: true}
}

// Fields implements integrations.Provider.
func (Provider) Fields() []integrations.Field {
	return []integrations.Field{
		{Key: "account", Kind: integrations.KindConfig, Required: true},
		{Key: "signing_secret", Kind: integrations.KindSecret, Required: true},
	}
}

// Normalize implements integrations.Provider.
func (Provider) Normalize(config, credentials map[string]string) (integrations.Account, error) {
	var bad []integrations.FieldError
	id := strings.ToLower(strings.TrimSpace(config["account"]))
	if !account.MatchString(id) {
		bad = append(bad, integrations.FieldError{Field: "config.account", Code: "invalid"})
	}
	sec := credentials["signing_secret"]
	if len(sec) < MinSecretLen {
		bad = append(bad, integrations.FieldError{Field: "credentials.signing_secret", Code: "too_short"})
	}
	if len(bad) > 0 {
		return integrations.Account{}, &integrations.ValidationError{Fields: bad}
	}
	return integrations.Account{
		ExternalID:  id,
		Config:      map[string]string{"account": id},
		Credentials: map[string]string{"signing_secret": sec},
	}, nil
}

// Verify implements integrations.Provider. The simulator has no remote account to ask.
func (Provider) Verify(ctx context.Context, _ integrations.Account) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("simulator: %w", err)
	}
	return nil
}

type envelope struct {
	Events []channels.InboundEvent `json:"events"`
}

// Envelope encodes events as the body of one webhook.
func Envelope(events ...channels.InboundEvent) []byte {
	b, err := json.Marshal(envelope{Events: events})
	if err != nil {
		panic("simulator: marshal envelope: " + err.Error()) // cannot happen: plain data
	}
	return b
}

// Message builds a text message of a contact.
func Message(eventID, contactRef, messageID, text string, at time.Time) channels.InboundEvent {
	return channels.InboundEvent{EventID: eventID, Kind: channels.KindMessage, ContactRef: contactRef,
		MessageID: messageID, Text: text, OccurredAt: at}
}

// Status builds a delivery-state event for a message omni sent.
func Status(eventID, contactRef, messageID, status string, at time.Time) channels.InboundEvent {
	return channels.InboundEvent{EventID: eventID, Kind: channels.KindStatus, ContactRef: contactRef,
		MessageID: messageID, Status: status, OccurredAt: at}
}

// Reaction builds the contact's reaction to a message (emoji "" removes it, spec 0045).
func Reaction(eventID, contactRef, messageID, emoji string, at time.Time) channels.InboundEvent {
	return channels.InboundEvent{EventID: eventID, Kind: channels.KindReaction, ContactRef: contactRef,
		MessageID: messageID, Text: emoji, OccurredAt: at}
}

// Parse decodes and validates a webhook body (ingestion, spec 0010, calls it after
// verifying the signature). Unknown fields, trailing data, empty or oversized bodies are
// errors. The error never includes the body.
func Parse(body []byte) ([]channels.InboundEvent, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	var env envelope
	if err := dec.Decode(&env); err != nil {
		return nil, errors.New("simulator: malformed body")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("simulator: malformed body")
	}
	if len(env.Events) == 0 || len(env.Events) > MaxEvents {
		return nil, errors.New("simulator: wrong number of events")
	}
	for _, e := range env.Events {
		if err := e.Validate(); err != nil {
			return nil, err
		}
	}
	return env.Events, nil
}

// Fault is something wrong the sender does on purpose.
type Fault string

// The faults a Sender can inject.
const (
	FaultNone           Fault = ""
	FaultBadSignature   Fault = "bad_signature"
	FaultStaleTimestamp Fault = "stale_timestamp"
	FaultMalformedBody  Fault = "malformed_body"
)

// Plan says how a batch is delivered.
type Plan struct {
	// Duplicates is how many extra copies of each event are sent (so 9 means 10 deliveries).
	Duplicates int
	// Shuffle sends the deliveries in a random order, fixed by Seed.
	Shuffle bool
	Seed    int64
	// Delay is waited between starting two deliveries (only when Parallel <= 1).
	Delay time.Duration
	// Parallel is the number of deliveries in flight at once (default 1).
	Parallel int
	// Fault is applied to every delivery.
	Fault Fault
}

// Result is the outcome of one delivery.
type Result struct {
	EventID string
	Status  int // 0 when the request failed before an answer
	Err     error
	// Latency is how long the request took, from sending to the answer.
	Latency time.Duration
}

// Sender posts signed webhooks to URL.
type Sender struct {
	URL    string
	Secret []byte
	HTTP   *http.Client
	Now    func() time.Time
}

// Send delivers every event as its own webhook according to plan and returns one Result
// per delivery, in the order they were started. A failed request is a Result, not an
// error: Send fails only when ctx ends.
func (s *Sender) Send(ctx context.Context, events []channels.InboundEvent, plan Plan) ([]Result, error) {
	var queue []channels.InboundEvent
	for _, e := range events {
		for range 1 + max(plan.Duplicates, 0) {
			queue = append(queue, e)
		}
	}
	if plan.Shuffle {
		//nolint:gosec // a seeded shuffle must be reproducible; it is not security
		r := rand.New(rand.NewPCG(uint64(plan.Seed), 0x6f6d6e69))
		r.Shuffle(len(queue), func(i, j int) { queue[i], queue[j] = queue[j], queue[i] })
	}
	results := make([]Result, len(queue))
	par := max(plan.Parallel, 1)
	sem := make(chan struct{}, par)
	var wg sync.WaitGroup
	for i, e := range queue {
		if i > 0 && plan.Delay > 0 && par == 1 {
			select {
			case <-time.After(plan.Delay):
			case <-ctx.Done():
				wg.Wait()
				return results, fmt.Errorf("simulator: %w", ctx.Err())
			}
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return results, fmt.Errorf("simulator: %w", ctx.Err())
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = s.deliver(ctx, e, plan.Fault)
		}()
	}
	wg.Wait()
	return results, ctx.Err()
}

func (s *Sender) deliver(ctx context.Context, e channels.InboundEvent, f Fault) Result {
	res := Result{EventID: e.EventID}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	at := now()
	body := Envelope(e)
	switch f {
	case FaultStaleTimestamp:
		at = at.Add(-time.Hour)
	case FaultMalformedBody:
		body = body[:len(body)/2]
	}
	sig := channels.Sign(s.Secret, at, body)
	if f == FaultBadSignature {
		sig = channels.Sign([]byte("not-the-secret-not-the-secret"), at, body)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL, bytes.NewReader(body))
	if err != nil {
		res.Err = fmt.Errorf("simulator: %w", err)
		return res
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(channels.HeaderTimestamp, at.UTC().Format(time.RFC3339))
	req.Header.Set(channels.HeaderSignature, sig)
	c := s.HTTP
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second}
	}
	started := time.Now()
	resp, err := c.Do(req)
	if err != nil {
		res.Err = fmt.Errorf("simulator: deliver: %w", err)
		return res
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	res.Latency = time.Since(started)
	res.Status = resp.StatusCode
	return res
}

// Tolerance is how far the timestamp of a webhook may be from the receiver's clock.
const Tolerance = 5 * time.Minute

// Receive implements the channels adapter port: verify the signature and parse the body.
func (Provider) Receive(credentials map[string]string, header http.Header, body []byte, now time.Time) ([]channels.InboundEvent, error) {
	err := channels.Verify([]byte(credentials["signing_secret"]),
		header.Get(channels.HeaderSignature), header.Get(channels.HeaderTimestamp), body, now, Tolerance)
	if err != nil {
		return nil, err
	}
	return Parse(body)
}

var _ channels.Adapter = Provider{}
