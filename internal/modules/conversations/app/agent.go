package app

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

// MaxPage and DefaultPage bound a list.
const (
	MaxPage     = 100
	DefaultPage = 30
)

// View is a conversation as a person sees it.
type View struct {
	domain.Conversation
	Unread bool
	// UnreadCount is how many messages of the contact the person has not read, at most 99.
	UnreadCount int
	// Subject of the newest email (spec 0039); empty outside email inboxes.
	Subject string
	Tags    []string
	// ReplyWindow is set only by Get (spec 0020): whether free text can be sent now.
	ReplyWindow *domain.ReplyWindow
	// Channel is set only by Get: what the channel of the conversation can send.
	Channel *ChannelCaps
	// Visitor is set only by Get, for a web widget conversation (spec 0028).
	Visitor *VisitorInfo
	// SLA is the SLA the conversation runs now (spec 0034), nil when none.
	SLA *SLASummary
}

// Page is a page of conversations; NextCursor is empty on the last one.
type Page struct {
	Items      []View
	NextCursor string
}

// Cursor is the keyset position of a list.
type Cursor struct {
	At time.Time
	ID uuid.UUID
}

func encodeCursor(c domain.Conversation) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d:%s", c.LastActivityAt.UnixMicro(), c.ID)))
}

func decodeCursor(s string) (*Cursor, error) {
	if s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, domain.ErrInvalidCursor
	}
	us, id, ok := strings.Cut(string(raw), ":")
	var micro int64
	if _, e := fmt.Sscanf(us, "%d", &micro); !ok || e != nil {
		return nil, domain.ErrInvalidCursor
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return nil, domain.ErrInvalidCursor
	}
	return &Cursor{At: time.UnixMicro(micro).UTC(), ID: u}, nil
}

func (s *Service) views(ctx context.Context, a Actor, list []domain.Conversation) ([]View, error) {
	ids := make([]uuid.UUID, len(list))
	for i, c := range list {
		ids[i] = c.ID
	}
	unread, err := s.d.Repo.UnreadCounts(ctx, a.UserID, ids)
	if err != nil {
		return nil, err
	}
	tags, err := s.d.Repo.TagsFor(ctx, ids)
	if err != nil {
		return nil, err
	}
	slas, err := s.slaOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	subjects, err := s.d.Repo.EmailSubjects(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]View, len(list))
	for i, c := range list {
		out[i] = View{Conversation: c, Unread: unread[c.ID] > 0, UnreadCount: unread[c.ID], Tags: tags[c.ID], Subject: subjects[c.ID]}
		if x, ok := slas[c.ID]; ok {
			out[i].SLA = &x
		}
	}
	return out, nil
}

// visible returns the conversation if its inbox is one the person may see; otherwise
// domain.ErrNotFound, the same as if it did not exist.
func (s *Service) visible(ctx context.Context, a Actor, c domain.Conversation) error {
	ids, err := s.d.Inboxes.VisibleIDs(ctx, a.UserID, a.Admin)
	if err != nil {
		return err
	}
	if !contains(ids, c.InboxID) {
		return domain.ErrNotFound
	}
	return s.inScope(ctx, a, c)
}

// inScope returns domain.ErrNotFound for a conversation the scope of the person's role hides
// (spec 0056 §5): the same as if it did not exist.
func (s *Service) inScope(ctx context.Context, a Actor, c domain.Conversation) error {
	if !a.Scope.Narrows() || (c.AssigneeID != nil && *c.AssigneeID == a.UserID) {
		return nil
	}
	if a.Scope == ScopeUnassignedAndOwn {
		if c.AssigneeID == nil {
			return nil
		}
		return domain.ErrNotFound
	}
	wrote, err := s.d.Repo.WroteIn(ctx, c.ID, a.UserID)
	if err != nil {
		return err
	}
	if !wrote {
		return domain.ErrNotFound
	}
	return nil
}

// List returns the conversations of the inboxes the person can see, newest activity first.
func (s *Service) List(ctx context.Context, f ListFilter) (Page, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return Page{}, err
	}
	if f.Status != "" && !f.Status.Valid() {
		return Page{}, domain.ErrNotFound
	}
	after, err := decodeCursor(f.Cursor)
	if err != nil {
		return Page{}, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultPage
	}
	limit = min(limit, MaxPage)
	if f.Mine {
		f.Assignee, f.Unassigned = a.UserID, false
	}
	f.Scope, f.ScopeUser = a.Scope, a.UserID
	var page Page
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		inboxes, err := s.d.Inboxes.VisibleIDs(ctx, a.UserID, a.Admin)
		if err != nil {
			return err
		}
		if f.Channel != "" {
			if inboxes, err = s.inboxesOf(ctx, inboxes, f.Channel); err != nil {
				return err
			}
		}
		if f.MyTeams {
			if f.Teams, err = s.myTeams(ctx, a.UserID); err != nil {
				return err
			}
		}
		f.OnlyIDs = nil
		if f.SLAAtRisk {
			f.OnlyIDs = []uuid.UUID{}
			if s.d.SLA != nil {
				if f.OnlyIDs, err = s.d.SLA.AtRisk(ctx); err != nil {
					return err
				}
			}
		}
		if f.Advanced, err = s.advanced(ctx, f.Filter); err != nil {
			return err
		}
		list, err := s.d.Repo.List(ctx, inboxes, f, after, limit+1)
		if err != nil {
			return err
		}
		if len(list) > limit {
			list = list[:limit]
			page.NextCursor = encodeCursor(list[limit-1])
		}
		page.Items, err = s.views(ctx, a, list)
		return err
	})
	return page, err
}

// inboxesOf keeps the inboxes whose channel is provider (spec 0065).
func (s *Service) inboxesOf(ctx context.Context, inboxes []uuid.UUID, provider string) ([]uuid.UUID, error) {
	out := []uuid.UUID{}
	for _, id := range inboxes {
		_, p, err := s.d.Inboxes.Channel(ctx, id)
		if err != nil {
			return nil, err
		}
		if p == provider {
			out = append(out, id)
		}
	}
	return out, nil
}

// ChannelCount is how many conversations of a contact one channel holds.
type ChannelCount struct {
	Channel string
	Count   int64
}

// ContactChannels counts the conversations of a contact the person can see, by channel (the
// provider of their inbox), most first (spec 0065).
func (s *Service) ContactChannels(ctx context.Context, contact uuid.UUID) ([]ChannelCount, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return nil, err
	}
	out := []ChannelCount{}
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		inboxes, err := s.d.Inboxes.VisibleIDs(ctx, a.UserID, a.Admin)
		if err != nil {
			return err
		}
		counts, err := s.d.Repo.CountByInbox(ctx, contact, inboxes, a.UserID, a.Scope)
		if err != nil {
			return err
		}
		by := map[string]int64{}
		for inbox, n := range counts {
			_, p, err := s.d.Inboxes.Channel(ctx, inbox)
			if err != nil {
				return err
			}
			by[p] += n
		}
		for p, n := range by {
			out = append(out, ChannelCount{Channel: p, Count: n})
		}
		slices.SortFunc(out, func(x, y ChannelCount) int {
			if c := cmp.Compare(y.Count, x.Count); c != 0 {
				return c
			}
			return strings.Compare(x.Channel, y.Channel)
		})
		return nil
	})
	return out, err
}

// Counts returns the numbers of the inbox tabs over the inboxes the person can see.
func (s *Service) Counts(ctx context.Context) (Counts, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return Counts{}, err
	}
	var out Counts
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		inboxes, err := s.d.Inboxes.VisibleIDs(ctx, a.UserID, a.Admin)
		if err != nil {
			return err
		}
		out, err = s.d.Repo.Count(ctx, inboxes, a.UserID, a.Scope)
		return err
	})
	return out, err
}

// Get returns one conversation.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (View, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return View{}, err
	}
	var out View
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		vs, err := s.views(ctx, a, []domain.Conversation{c})
		if err != nil {
			return err
		}
		out = vs[0]
		if s.d.Channels == nil {
			return nil
		}
		w, caps, err := s.window(ctx, c)
		if err != nil {
			return err
		}
		out.ReplyWindow, out.Channel = &w, &caps
		out.Visitor, err = s.visitor(ctx, c, caps)
		return err
	})
	return out, err
}

// Events returns the timeline of a conversation.
func (s *Service) Events(ctx context.Context, id uuid.UUID) ([]domain.Event, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.Event
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		out, err = s.d.Repo.ListEvents(ctx, id)
		return err
	})
	return out, err
}

// Start returns the active conversation of a contact in an inbox, creating or reopening it
// (an agent writes first). created is true for a new one. The contact must be writable.
func (s *Service) Start(ctx context.Context, inbox, contact uuid.UUID) (v View, created bool, err error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return View{}, false, err
	}
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		ids, err := s.d.Inboxes.VisibleIDs(ctx, a.UserID, a.Admin)
		if err != nil {
			return err
		}
		if !contains(ids, inbox) {
			return domain.ErrNotFound
		}
		ok, err := s.d.Contacts.Writable(ctx, contact)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrContactBlocked
		}
		uid := a.UserID
		o, err := s.FindOrCreate(ctx, inbox, contact, domain.ActorUser, &uid)
		if err != nil {
			return err
		}
		created = o.Created
		if !created {
			// An active conversation the person's role does not see stays hidden (spec 0056).
			if err := s.inScope(ctx, a, o.Conversation); err != nil {
				return err
			}
		}
		v = View{Conversation: o.Conversation}
		return nil
	})
	return v, created, err
}

// Resolve closes a conversation. version is the one the caller read (If-Match). A conversation
// with a required attribute empty is not resolved (*customattrs.MissingError, spec 0053).
func (s *Service) Resolve(ctx context.Context, id uuid.UUID, version int32) (View, error) {
	return s.transition(ctx, id, version, domain.StatusResolved, domain.EventResolved, nil)
}

// ResolveWith stores the attribute values of r and then resolves, in one transaction (spec
// 0053: the values the person filled in to be able to resolve).
func (s *Service) ResolveWith(ctx context.Context, id uuid.UUID, version int32, r customattrs.Request) (View, error) {
	return s.transition(ctx, id, version, domain.StatusResolved, domain.EventResolved, &r)
}

// Reopen brings a resolved conversation back to open.
func (s *Service) Reopen(ctx context.Context, id uuid.UUID, version int32) (View, error) {
	return s.transition(ctx, id, version, domain.StatusOpen, domain.EventReopened, nil)
}

func (s *Service) transition(ctx context.Context, id uuid.UUID, version int32, to domain.Status, kind string, attrs *customattrs.Request) (View, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return View{}, err
	}
	var out View
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		// Lock first: an incoming message takes the same lock, so one of the two goes
		// first and the other sees the result (the message wins over a resolve, which then
		// fails with a version conflict and the agent reloads).
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		if version != 0 && c.Version != version {
			return domain.ErrVersionConflict
		}
		if (to == domain.StatusResolved && !domain.CanResolve(c.Status)) || (to == domain.StatusOpen && !domain.CanReopen(c.Status)) {
			return domain.ErrInvalidTransition
		}
		if to == domain.StatusResolved {
			if attrs != nil && len(attrs.Set)+len(attrs.Unset) > 0 {
				if s.d.Attributes == nil {
					return errNoAttributes
				}
				if c, err = s.applyAttributes(ctx, a, c, *attrs); err != nil {
					return err
				}
			}
			if err := s.requireToResolve(ctx, a, c); err != nil {
				return err
			}
		}
		if c, err = s.leaveFlow(ctx, a, c, domain.FlowClosed); err != nil {
			return err
		}
		now := s.d.Clock.Now()
		owner := c.AssigneeID
		c, err = s.d.Repo.SetStatus(ctx, id, to, 0, to == domain.StatusOpen, now)
		if err != nil {
			return err
		}
		if err := s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{ID: s.d.IDs.New(), ConversationID: id, Kind: kind, CreatedAt: now})); err != nil {
			return err
		}
		// Spec 0027: resolving frees room for the owner; reopening without an owner puts it
		// in the queue.
		switch {
		case to == domain.StatusResolved && owner != nil:
			err = s.trigger(ctx, c.InboxID, owner)
		case to == domain.StatusOpen && c.AssigneeID == nil:
			err = s.trigger(ctx, c.InboxID, nil)
		}
		if err != nil {
			return err
		}
		if err := s.announce(ctx, NoticeConversationUpdated, c, nil); err != nil {
			return err
		}
		vs, err := s.views(ctx, a, []domain.Conversation{c})
		if err != nil {
			return err
		}
		out = vs[0]
		if s.d.Channels == nil {
			return nil
		}
		w, caps, err := s.window(ctx, c)
		if err != nil {
			return err
		}
		out.ReplyWindow, out.Channel = &w, &caps
		return nil
	})
	return out, err
}

// MaxSnoozeAhead is how far ahead a person may snooze a conversation (spec 0052 §7).
const MaxSnoozeAhead = 365 * 24 * time.Hour

// SnoozeAs puts an active conversation aside until a time, or without one until the contact
// writes (spec 0052 §4). Snoozing again at the same time changes nothing.
func (s *Service) SnoozeAs(ctx context.Context, id uuid.UUID, until *time.Time) (View, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return View{}, err
	}
	now := s.d.Clock.Now()
	if until != nil && (!until.After(now) || until.After(now.Add(MaxSnoozeAhead))) {
		return View{}, domain.ErrInvalidSnooze
	}
	var out View
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		if !c.Status.Active() {
			return domain.ErrConversationResolved
		}
		same := c.Status == domain.StatusSnoozed &&
			((until == nil && c.SnoozedUntil == nil) || (until != nil && c.SnoozedUntil != nil && c.SnoozedUntil.Equal(*until)))
		if !same {
			if c, err = s.leaveFlow(ctx, a, c, domain.FlowClosed); err != nil {
				return err
			}
			if c, err = s.d.Repo.Snooze(ctx, id, until, now); err != nil {
				return err
			}
			if err := s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{ID: s.d.IDs.New(), ConversationID: id, Kind: domain.EventSnoozed, CreatedAt: now})); err != nil {
				return err
			}
			if err := s.announce(ctx, NoticeConversationUpdated, c, nil); err != nil {
				return err
			}
		}
		vs, err := s.views(ctx, a, []domain.Conversation{c})
		if err != nil {
			return err
		}
		out = vs[0]
		if s.d.Channels == nil {
			return nil
		}
		w, caps, err := s.window(ctx, c)
		if err != nil {
			return err
		}
		out.ReplyWindow, out.Channel = &w, &caps
		return nil
	})
	return out, err
}

// MarkRead moves the person's read position forward to seq (never back, never past the last
// message). It is idempotent.
func (s *Service) MarkRead(ctx context.Context, id uuid.UUID, seq int64) error {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return err
	}
	if seq < 0 {
		return errors.New("conversations: negative position")
	}
	return s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		seq = min(seq, c.LastSeq)
		if err := s.d.Repo.MarkRead(ctx, id, a.UserID, seq, s.d.Clock.Now()); err != nil {
			return err
		}
		if s.d.Notifier == nil {
			return nil
		}
		return s.d.Notifier.ConversationRead(ctx, id, a.UserID, seq) // spec 0030 §5.7
	})
}

// SetTyping tells the contact of a conversation that the person is (or stopped) writing
// (spec 0028). Nothing is stored; channels other than the web widget never show it.
func (s *Service) SetTyping(ctx context.Context, id uuid.UUID, on bool) error {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		if s.d.Publisher == nil {
			return nil
		}
		return s.d.Publisher.Publish(ctx, Notice{
			Type: NoticeConversationTyping, InboxID: c.InboxID, ConversationID: c.ID, ContactID: c.ContactID, Typing: on,
		})
	})
}

func contains(ids []uuid.UUID, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}
