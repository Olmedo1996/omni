package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/calls/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Service runs the use cases.
type Service struct{ d Deps }

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	return &Service{d: d}
}

func tenantCtx(ctx context.Context, tenant uuid.UUID) context.Context {
	return ptenancy.WithTenantID(ctx, tenant)
}

// Event is a call event of a connection, accepted by the channels pipeline: the contact is
// known and not blocked.
type Event struct {
	Inbox, Contact uuid.UUID
	CallID         string
	Kind           string // connect, terminate or status
	Direction      string
	SDP            string
	Status         string // the provider's: COMPLETED or FAILED at terminate
	Duration       int
	ErrorCode      string
	At             time.Time
	// Permanent and ExpiresAt come with the customer's permission to be called (Kind permission).
	Permanent bool
	ExpiresAt *time.Time
}

// The provider's states at terminate.
const (
	ProviderCompleted = "COMPLETED"
	ProviderFailed    = "FAILED"
)

// HandleEvent applies a call event, in the transaction of the receipt (ctx). A repeated or
// late event changes nothing.
func (s *Service) HandleEvent(ctx context.Context, e Event) error {
	if e.Kind == KindPermission {
		return s.permissionReply(ctx, e)
	}
	if e.Direction == domain.Outbound {
		return s.outboundEvent(ctx, e)
	}
	switch e.Kind {
	case "connect":
		return s.ringing(ctx, e)
	case "terminate":
		return s.terminated(ctx, e)
	}
	return nil
}

func (s *Service) tenant(ctx context.Context) (uuid.UUID, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return uuid.Nil, ptenancy.ErrNoTenant
	}
	return t, nil
}

// ringing records a call the customer started and rings the agents who can take it, or
// rejects it at once with the reason.
func (s *Service) ringing(ctx context.Context, e Event) error {
	tenant, err := s.tenant(ctx)
	if err != nil {
		return err
	}
	if !domain.ValidSDP(e.SDP) {
		return nil
	}
	if _, err := s.d.Repo.LockByProvider(ctx, e.Inbox, e.CallID); err == nil {
		return nil // already recorded (or it ended before this connect arrived)
	} else if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	conversation, err := s.d.Conversations.FindOrCreate(ctx, e.Inbox, e.Contact)
	if err != nil {
		return err
	}
	now := s.d.Clock.Now()
	c, inserted, err := s.d.Repo.InsertCall(ctx, domain.Call{
		ID: s.d.IDs.New(), InboxID: e.Inbox, ConversationID: conversation, Provider: domain.ProviderWhatsApp,
		ProviderCallID: e.CallID, Direction: domain.Inbound, Status: domain.StatusRinging, RingingAt: e.At, SDPOffer: e.SDP,
	}, now)
	if err != nil || !inserted {
		return err
	}
	if err := s.d.Conversations.CallEvent(ctx, CallLine{Conversation: conversation, Call: c.ID, Kind: EventCallStarted,
		Fields: []string{domain.Inbound}, At: e.At}); err != nil {
		return err
	}
	reason, ring, err := s.candidates(ctx, e.Inbox, now)
	if err != nil {
		return err
	}
	if reason != "" {
		return s.miss(ctx, tenant, c, reason, now, true)
	}
	for _, u := range ring {
		if err := s.d.Repo.InsertRing(ctx, c.ID, u, now); err != nil {
			return err
		}
	}
	return s.d.Publish.CallsChanged(ctx, tenant, ring)
}

// candidates returns who a new call of the inbox rings, or why it rings nobody.
func (s *Service) candidates(ctx context.Context, inbox uuid.UUID, now time.Time) (domain.Reason, []uuid.UUID, error) {
	set, _, err := s.d.Repo.Settings(ctx, inbox)
	if err != nil {
		return "", nil, err
	}
	if !set.Enabled {
		return domain.ReasonCallsOff, nil, nil
	}
	if set.UseInboxHours && s.d.Hours != nil {
		h, err := s.d.Hours.InboxHours(ctx, inbox)
		if err != nil {
			return "", nil, err
		}
		if !h.Open(now) {
			return domain.ReasonOutsideHours, nil, nil
		}
	}
	members, err := s.d.Inboxes.Members(ctx, inbox)
	if err != nil || len(members) == 0 {
		return domain.ReasonNobodyAvailable, nil, err
	}
	accepting, err := s.d.Repo.AcceptingCalls(ctx, members)
	if err != nil || len(accepting) == 0 {
		return domain.ReasonNobodyAvailable, nil, err
	}
	online, err := s.d.Presence.Receiving(ctx, accepting)
	if err != nil || len(online) == 0 {
		return domain.ReasonNobodyAvailable, nil, err
	}
	busy, err := s.d.Repo.Busy(ctx, online)
	if err != nil {
		return "", nil, err
	}
	out := without(online, busy)
	if len(out) == 0 {
		return domain.ReasonNobodyAvailable, nil, nil
	}
	return "", out, nil
}

func without(list, drop []uuid.UUID) []uuid.UUID {
	skip := make(map[uuid.UUID]bool, len(drop))
	for _, u := range drop {
		skip[u] = true
	}
	var out []uuid.UUID
	for _, u := range list {
		if !skip[u] {
			out = append(out, u)
		}
	}
	return out
}

// miss ends a ringing call as missed for reason, tells the people it rang, rejects it at the
// provider when reject is set (the provider still rings it), and queues the missed-call
// message.
func (s *Service) miss(ctx context.Context, tenant uuid.UUID, c domain.Call, reason domain.Reason, at time.Time, reject bool) error {
	ended, ok, err := s.d.Repo.End(ctx, c.ID, domain.Missed(reason, at))
	if err != nil || !ok {
		return err
	}
	if err := s.ended(ctx, tenant, ended); err != nil {
		return err
	}
	if reject {
		if err := s.d.Jobs.ProviderAction(ctx, tenant, c.ID, ActionReject); err != nil {
			return err
		}
	}
	if reason.SendsMissedMessage() {
		return s.d.Jobs.MissedMessage(ctx, tenant, c.ID)
	}
	return nil
}

// ended writes the end of a call in its conversation and tells the people it concerns.
func (s *Service) ended(ctx context.Context, tenant uuid.UUID, c domain.Call) error {
	fields := []string{string(c.Status), string(c.Reason), "", "", c.Direction}
	if c.Duration != nil {
		fields[2] = strconv.Itoa(*c.Duration)
	}
	if c.AcceptedBy != nil {
		fields[3] = c.AcceptedBy.String()
	}
	actor := c.AcceptedBy
	if c.Direction == domain.Outbound {
		actor = c.StartedBy
	}
	if err := s.d.Conversations.CallEvent(ctx, CallLine{Conversation: c.ConversationID, Call: c.ID, Kind: EventCallEnded,
		Fields: fields, Actor: actor, At: *c.EndedAt}); err != nil {
		return err
	}
	return s.tell(ctx, tenant, c)
}

// tell publishes a change of the call to every person it rang and to the one who answered.
func (s *Service) tell(ctx context.Context, tenant uuid.UUID, c domain.Call) error {
	rings, err := s.d.Repo.Rings(ctx, c.ID)
	if err != nil {
		return err
	}
	users := make([]uuid.UUID, 0, len(rings)+1)
	seen := map[uuid.UUID]bool{}
	for _, r := range rings {
		if !seen[r.UserID] {
			seen[r.UserID] = true
			users = append(users, r.UserID)
		}
	}
	for _, u := range []*uuid.UUID{c.AcceptedBy, c.StartedBy} {
		if u != nil && !seen[*u] {
			seen[*u] = true
			users = append(users, *u)
		}
	}
	if len(users) == 0 {
		return nil
	}
	return s.d.Publish.CallsChanged(ctx, tenant, users)
}

// terminated applies the provider's end of a call.
func (s *Service) terminated(ctx context.Context, e Event) error {
	tenant, err := s.tenant(ctx)
	if err != nil {
		return err
	}
	c, err := s.d.Repo.LockByProvider(ctx, e.Inbox, e.CallID)
	if errors.Is(err, domain.ErrNotFound) {
		return s.lateStart(ctx, tenant, e)
	}
	if err != nil || !c.Status.Live() {
		return err
	}
	if c.Status == domain.StatusRinging {
		return s.miss(ctx, tenant, c, domain.ReasonNobodyAnswered, e.At, false)
	}
	end := domain.Ended(c, e.At, e.Duration)
	if e.Status == ProviderFailed && end.Duration == nil {
		end = domain.End{Status: domain.StatusFailed, Reason: domain.ReasonProviderFailed, At: e.At, ErrorCode: e.ErrorCode}
	}
	ended, ok, err := s.d.Repo.End(ctx, c.ID, end)
	if err != nil || !ok {
		return err
	}
	return s.ended(ctx, tenant, ended)
}

// lateStart records a call whose end arrived before its start: it rang nobody.
func (s *Service) lateStart(ctx context.Context, tenant uuid.UUID, e Event) error {
	conversation, err := s.d.Conversations.FindOrCreate(ctx, e.Inbox, e.Contact)
	if err != nil {
		return err
	}
	now := s.d.Clock.Now()
	at := e.At
	c, inserted, err := s.d.Repo.InsertCall(ctx, domain.Call{
		ID: s.d.IDs.New(), InboxID: e.Inbox, ConversationID: conversation, Provider: domain.ProviderWhatsApp,
		ProviderCallID: e.CallID, Direction: domain.Inbound, Status: domain.StatusMissed, Reason: domain.ReasonNobodyAnswered,
		RingingAt: at, EndedAt: &at,
	}, now)
	if err != nil || !inserted {
		return err
	}
	if err := s.d.Conversations.CallEvent(ctx, CallLine{Conversation: conversation, Call: c.ID, Kind: EventCallStarted,
		Fields: []string{domain.Inbound}, At: at}); err != nil {
		return err
	}
	return s.ended(ctx, tenant, c)
}

// View is a call as the panel shows it.
type View struct {
	domain.Call
	ContactID          uuid.UUID
	ContactName        string
	ConversationNumber int64
	InboxName          string
	// Rings for the person asking: whether it still rings for them.
	RingsForMe bool
}

func (s *Service) views(ctx context.Context, cs []domain.Call) ([]View, error) {
	convs := make([]uuid.UUID, 0, len(cs))
	inboxes := make([]uuid.UUID, 0, len(cs))
	for _, c := range cs {
		convs = append(convs, c.ConversationID)
		inboxes = append(inboxes, c.InboxID)
	}
	infos, err := s.d.Conversations.Infos(ctx, convs)
	if err != nil {
		return nil, err
	}
	names, err := s.d.Inboxes.Names(ctx, inboxes)
	if err != nil {
		return nil, err
	}
	out := make([]View, 0, len(cs))
	for _, c := range cs {
		v := View{Call: c, InboxName: names[c.InboxID]}
		if i, ok := infos[c.ConversationID]; ok {
			v.ContactID, v.ContactName, v.ConversationNumber = i.ContactID, i.ContactName, i.Number
		}
		out = append(out, v)
	}
	return out, nil
}

// Live returns the calls that ring for the person and the one they are in.
func (s *Service) Live(ctx context.Context) ([]View, error) {
	a, err := s.d.Auth.Agent(ctx)
	if err != nil {
		return nil, err
	}
	var out []View
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		cs, err := s.d.Repo.Live(ctx, a.UserID)
		if err != nil {
			return err
		}
		// The call window reads this every few seconds from any page: while the person is in a
		// call it keeps them present, so the sweep does not take a call they are on as lost.
		if slices.ContainsFunc(cs, func(c domain.Call) bool {
			return c.Status == domain.StatusInProgress && c.AcceptedBy != nil && *c.AcceptedBy == a.UserID
		}) {
			if err := s.d.Presence.Seen(ctx, []uuid.UUID{a.UserID}); err != nil {
				return err
			}
		}
		var seen []domain.Call
		for _, c := range cs {
			ok, err := s.d.Conversations.CanSee(ctx, c.ConversationID)
			if err != nil {
				return err
			}
			if ok {
				seen = append(seen, c)
			}
		}
		vs, err := s.views(ctx, seen)
		for i := range vs {
			vs[i].RingsForMe = vs[i].Status == domain.StatusRinging && vs[i].Direction == domain.Inbound
		}
		out = vs
		return err
	})
	return out, err
}

// visibleCall reads a call the person may see (its conversation), locked when lock is set.
func (s *Service) visibleCall(ctx context.Context, id uuid.UUID, lock bool) (domain.Call, error) {
	c, err := s.d.Repo.Call(ctx, id, lock)
	if err != nil {
		return domain.Call{}, err
	}
	ok, err := s.d.Conversations.CanSee(ctx, c.ConversationID)
	if err != nil {
		return domain.Call{}, err
	}
	if !ok {
		return domain.Call{}, domain.ErrNotFound
	}
	return c, nil
}

// Get returns a call; its offer only while it rings for the person.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (View, error) {
	a, err := s.d.Auth.Agent(ctx)
	if err != nil {
		return View{}, err
	}
	var out View
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		c, err := s.visibleCall(ctx, id, false)
		if err != nil {
			return err
		}
		mine := false
		if c.Status == domain.StatusRinging {
			rings, err := s.d.Repo.Rings(ctx, c.ID)
			if err != nil {
				return err
			}
			for _, r := range rings {
				if r.UserID == a.UserID && r.RejectedAt == nil {
					mine = true
				}
			}
		}
		if !mine {
			c.SDPOffer = ""
		}
		if c.StartedBy == nil || *c.StartedBy != a.UserID {
			c.SDPAnswer = ""
		}
		vs, err := s.views(ctx, []domain.Call{c})
		if err != nil {
			return err
		}
		out = vs[0]
		out.RingsForMe = mine
		return nil
	})
	return out, err
}

// Page is a page of calls; Next is where the next page starts, nil on the last one. A call of
// a conversation the person may not see is left out, so a page may hold fewer than the limit.
type Page struct {
	Items []View
	Next  *Cursor
}

// Cursor is where a page of calls starts: after the call created at At with id ID.
type Cursor struct {
	At time.Time
	ID uuid.UUID
}

// List lists the calls of the inboxes the person sees, newest first.
func (s *Service) List(ctx context.Context, f Filter) (Page, error) {
	a, err := s.d.Auth.Agent(ctx)
	if err != nil {
		return Page{}, err
	}
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	var out Page
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		inboxes, err := s.d.Inboxes.Visible(ctx, a)
		if err != nil {
			return err
		}
		if !a.Admin {
			if len(inboxes) == 0 {
				return nil
			}
			f.Inboxes = inboxes
		}
		cs, err := s.d.Repo.List(ctx, f)
		if err != nil {
			return err
		}
		if len(cs) == f.Limit {
			last := cs[len(cs)-1]
			out.Next = &Cursor{At: last.CreatedAt, ID: last.ID}
		}
		var seen []domain.Call
		for _, c := range cs {
			ok, err := s.d.Conversations.CanSee(ctx, c.ConversationID)
			if err != nil {
				return err
			}
			if ok {
				c.SDPOffer, c.SDPAnswer = "", ""
				seen = append(seen, c)
			}
		}
		out.Items, err = s.views(ctx, seen)
		return err
	})
	return out, err
}

// Accept answers a ringing call with the answer of the person's browser: the first who
// answers takes it (spec 0069 §6). The provider is told after the call is theirs; when it
// refuses, the call fails.
func (s *Service) Accept(ctx context.Context, id uuid.UUID, sdp string) (View, error) {
	a, err := s.d.Auth.Agent(ctx)
	if err != nil {
		return View{}, err
	}
	if !domain.ValidSDP(sdp) {
		return View{}, domain.ErrInvalidSDP
	}
	var c domain.Call
	var connection uuid.UUID
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		cur, err := s.visibleCall(ctx, id, true)
		if err != nil {
			return err
		}
		switch {
		case cur.Status == domain.StatusInProgress && cur.AcceptedBy != nil && *cur.AcceptedBy == a.UserID:
			c = cur // a repeat of the same person's answer
			return nil
		case cur.Status == domain.StatusInProgress:
			return domain.ErrTaken
		case cur.Status != domain.StatusRinging:
			return domain.ErrEnded
		case cur.Direction != domain.Inbound:
			return domain.ErrNotYours // the customer answers a call the business starts
		}
		in, err := s.d.Inboxes.Inbox(ctx, cur.InboxID)
		if err != nil {
			return err
		}
		connection = in.ConnectionID
		got, ok, err := s.d.Repo.Answer(ctx, cur.ID, a.UserID, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrTaken
		}
		if c, err = s.recordIfAsked(ctx, got); err != nil {
			return err
		}
		return s.tell(ctx, a.TenantID, c)
	})
	if err != nil || connection == uuid.Nil {
		if err != nil {
			return View{}, err
		}
		return s.Get(ctx, id)
	}
	if perr := s.d.Provider.Answer(ctx, a.TenantID, connection, c.ProviderCallID, sdp); perr != nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "calls: the provider refused the answer",
			slog.String("call_id", c.ID.String()), slog.String("error", perr.Error()))
		if err := s.fail(ctx, a.TenantID, c.ID); err != nil {
			return View{}, err
		}
		return View{}, domain.ErrProviderFailed
	}
	if err := s.d.Conversations.Claim(ctx, c.ConversationID); err != nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "calls: claim the conversation of an answered call",
			slog.String("call_id", c.ID.String()), slog.String("error", err.Error()))
	}
	return s.Get(ctx, id)
}

// fail ends a call the provider refused to connect.
func (s *Service) fail(ctx context.Context, tenant, id uuid.UUID) error {
	return s.d.Tx.WithTenant(tenantCtx(ctx, tenant), func(ctx context.Context) error {
		ended, ok, err := s.d.Repo.End(ctx, id, domain.End{Status: domain.StatusFailed, Reason: domain.ReasonProviderFailed, At: s.d.Clock.Now()})
		if err != nil || !ok {
			return err
		}
		return s.ended(ctx, tenant, ended)
	})
}

// Reject stops a call ringing for the person. When nobody is left to ring, the call is
// rejected at the provider and missed.
func (s *Service) Reject(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Agent(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		c, err := s.visibleCall(ctx, id, true)
		if err != nil {
			return err
		}
		if c.Status != domain.StatusRinging || c.Direction != domain.Inbound {
			return nil
		}
		now := s.d.Clock.Now()
		changed, err := s.d.Repo.RejectRing(ctx, c.ID, a.UserID, now)
		if err != nil || !changed {
			return err
		}
		rings, err := s.d.Repo.Rings(ctx, c.ID)
		if err != nil {
			return err
		}
		for _, r := range rings {
			if r.RejectedAt == nil {
				return s.d.Publish.CallsChanged(ctx, a.TenantID, []uuid.UUID{a.UserID})
			}
		}
		return s.miss(ctx, a.TenantID, c, domain.ReasonRejected, now, true)
	})
}

// End hangs up the person's call and tells the provider.
func (s *Service) End(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Agent(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		c, err := s.visibleCall(ctx, id, true)
		if err != nil {
			return err
		}
		if !c.Status.Live() {
			return nil
		}
		now := s.d.Clock.Now()
		end := domain.Ended(c, now, 0)
		// Its agent hangs up; an administrator may end a call left open (a panel that crashed).
		mine := c.AcceptedBy != nil && *c.AcceptedBy == a.UserID
		calling := c.Status == domain.StatusRinging && c.Direction == domain.Outbound && c.StartedBy != nil && *c.StartedBy == a.UserID
		switch {
		case calling:
			end = domain.End{Status: domain.StatusNoAnswer, Reason: domain.ReasonCancelled, At: now}
		case c.Status != domain.StatusInProgress || (!mine && !a.Admin):
			return domain.ErrNotYours
		}
		ended, ok, err := s.d.Repo.End(ctx, c.ID, end)
		if err != nil || !ok {
			return err
		}
		if err := s.ended(ctx, a.TenantID, ended); err != nil {
			return err
		}
		return s.d.Jobs.ProviderAction(ctx, a.TenantID, c.ID, ActionTerminate)
	})
}

// RunProviderAction rejects or ends a call at the provider (a job, outside any transaction).
func (s *Service) RunProviderAction(ctx context.Context, tenant, id uuid.UUID, action string) error {
	var c domain.Call
	var connection uuid.UUID
	err := s.d.Tx.WithTenant(tenantCtx(ctx, tenant), func(ctx context.Context) error {
		var err error
		if c, err = s.d.Repo.Call(ctx, id, false); err != nil {
			return err
		}
		in, err := s.d.Inboxes.Inbox(ctx, c.InboxID)
		connection = in.ConnectionID
		return err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return nil // the conversation or the inbox is gone
	}
	if err != nil {
		return err
	}
	switch action {
	case ActionReject:
		return s.d.Provider.Reject(ctx, tenant, connection, c.ProviderCallID)
	case ActionTerminate:
		return s.d.Provider.Terminate(ctx, tenant, connection, c.ProviderCallID)
	}
	return fmt.Errorf("calls: unknown provider action %q", action)
}

// SendMissedMessage sends the inbox's missed-call message in the call's conversation (a job).
// The client message id comes from the call, so a retry never sends twice.
func (s *Service) SendMissedMessage(ctx context.Context, tenant, id uuid.UUID) error {
	return s.d.Tx.WithTenant(tenantCtx(ctx, tenant), func(ctx context.Context) error {
		c, err := s.d.Repo.Call(ctx, id, false)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		set, _, err := s.d.Repo.Settings(ctx, c.InboxID)
		if err != nil || set.MissedMessage == "" {
			return err
		}
		_, problem, err := s.d.Conversations.SendMissed(ctx, c.ConversationID, set.MissedMessage, "call-missed-"+c.ID.String())
		if err == nil && problem != "" {
			s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "calls: missed-call message not sent",
				slog.String("call_id", c.ID.String()), slog.String("reason", problem))
		}
		return err
	})
}

// Sweep ends, company by company, the calls that rang longer than the provider allows and
// the answered calls whose agent closed the panel (spec 0069 §6). It is the periodic job.
func (s *Service) Sweep(ctx context.Context) error {
	var tenants []uuid.UUID
	err := s.d.Tx.WithoutTenant(ctx, "calls: list companies to sweep", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	})
	if err != nil {
		return err
	}
	for _, t := range tenants {
		if err := s.sweep(ctx, t); err != nil {
			s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "calls: sweep of a company failed",
				slog.String("tenant_id", t.String()), slog.String("error", err.Error()))
		}
	}
	return nil
}

// sweepBatch bounds what one sweep of a company changes.
const sweepBatch = 100

func (s *Service) sweep(ctx context.Context, tenant uuid.UUID) error {
	return s.d.Tx.WithTenant(tenantCtx(ctx, tenant), func(ctx context.Context) error {
		now := s.d.Clock.Now()
		stale, err := s.d.Repo.StaleRinging(ctx, now.Add(-domain.RingTimeout), sweepBatch)
		if err != nil {
			return err
		}
		for _, c := range stale {
			if c.Direction == domain.Outbound {
				if err := s.unanswered(ctx, tenant, c, now); err != nil {
					return err
				}
				continue
			}
			if err := s.miss(ctx, tenant, c, domain.ReasonNobodyAnswered, now, true); err != nil {
				return err
			}
		}
		if err := s.sweepRecordings(ctx, tenant, now); err != nil {
			return err
		}
		live, err := s.d.Repo.InProgress(ctx, sweepBatch)
		if err != nil || len(live) == 0 {
			return err
		}
		var agents []uuid.UUID
		for _, c := range live {
			if c.AcceptedBy != nil {
				agents = append(agents, *c.AcceptedBy)
			}
		}
		online, err := s.d.Presence.Receiving(ctx, agents)
		if err != nil {
			return err
		}
		here := map[uuid.UUID]bool{}
		for _, u := range online {
			here[u] = true
		}
		for _, c := range live {
			if c.AcceptedBy != nil && here[*c.AcceptedBy] {
				continue
			}
			end := domain.Ended(c, now, 0)
			end.Reason = domain.ReasonAgentLost
			ended, ok, err := s.d.Repo.End(ctx, c.ID, end)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			if err := s.ended(ctx, tenant, ended); err != nil {
				return err
			}
			if err := s.d.Jobs.ProviderAction(ctx, tenant, c.ID, ActionTerminate); err != nil {
				return err
			}
		}
		return nil
	})
}
