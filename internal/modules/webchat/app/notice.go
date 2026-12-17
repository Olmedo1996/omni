package app

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// NoticeDelay is how long after an agent's reply the notice job looks: time for a
// visitor with the widget open to read it there.
const NoticeDelay = 2 * time.Minute

// Notice is a pending email notice: an agent answered a visitor on a widget connection.
type Notice struct {
	TenantID, ConnectionID, ContactID uuid.UUID
}

// NoticeQueue enqueues the notice job in the transaction of ctx.
type NoticeQueue interface {
	Enqueue(ctx context.Context, n Notice, at time.Time) error
}

// NoticeEmail is the content of a notice ("You have a reply from X").
type NoticeEmail struct {
	To, Locale, InboxName, AgentName, Link string
}

// Mailer sends the notice. It is called with no transaction open.
type Mailer interface {
	SendNotice(ctx context.Context, e NoticeEmail) error
}

// ScheduleNotice is called when an agent's message goes to a widget visitor: the job
// decides later whether an email is due. A failure here never fails the delivery.
func (s *Service) ScheduleNotice(ctx context.Context, connection, contact uuid.UUID) error {
	if s.d.Notices == nil {
		return nil
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		return s.d.Notices.Enqueue(ctx, Notice{TenantID: tenant, ConnectionID: connection, ContactID: contact}, s.d.Clock.Now().Add(NoticeDelay))
	})
}

// SendNotice emails the visitor that an agent answered (spec 0028 P7) when all hold: the
// visitor has an email and is not blocked, has no widget open, has not read the reply,
// and no notice of the conversation went out in the last 30 minutes. The claim is
// stored before the email goes: a failed send is not retried, so nobody gets two.
func (s *Service) SendNotice(ctx context.Context, n Notice) error {
	if s.d.Mailer == nil {
		return nil
	}
	// The job's company comes from its metadata (spec 0005); args that name another
	// company, or a job without one, never run (the worker cancels it).
	if got, ok := ptenancy.TenantID(ctx); !ok || got != n.TenantID {
		return domain.ErrJobTenantMismatch
	}
	var email *NoticeEmail
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		email, err = s.notice(ctx, n)
		return err
	})
	if err != nil || email == nil {
		return err
	}
	return s.d.Mailer.SendNotice(ctx, *email)
}

func (s *Service) notice(ctx context.Context, n Notice) (*NoticeEmail, error) {
	now := s.d.Clock.Now()
	in, err := s.d.Inboxes.ByConnection(ctx, n.ConnectionID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && in.Archived) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	contact, err := s.d.Contacts.Get(ctx, n.ContactID)
	if err != nil || contact.Blocked || contact.Email == nil {
		return nil, ignoreMissing(err)
	}
	online, err := s.d.Repo.ContactOnline(ctx, n.ConnectionID, n.ContactID, now)
	if err != nil || online {
		return nil, err
	}
	conv, err := s.d.Conversations.Latest(ctx, in.ID, n.ContactID)
	if err != nil {
		return nil, ignoreMissing(err)
	}
	seen, err := s.d.Repo.SeenSeq(ctx, conv.ID)
	if err != nil {
		return nil, err
	}
	msgs, _, err := s.d.Conversations.Messages(ctx, in.ID, n.ContactID, conv.ID, 0, seen, PageSize)
	if err != nil {
		return nil, err
	}
	var last *Message
	for i := range msgs {
		if !msgs[i].Incoming {
			last = &msgs[i]
		}
	}
	if last == nil {
		return nil, nil // read in the widget, or nothing new from an agent
	}
	ok, err := s.d.Repo.ClaimNotice(ctx, conv.ID, now, now.Add(-NoticeEvery))
	if err != nil || !ok {
		return nil, err
	}
	st, err := s.d.Repo.Widget(ctx, n.ConnectionID)
	if err != nil {
		return nil, err
	}
	page, err := s.d.Repo.LatestPage(ctx, n.ConnectionID, n.ContactID)
	if err != nil {
		return nil, ignoreMissing(err)
	}
	e := &NoticeEmail{To: *contact.Email, Locale: st.Locale, InboxName: in.Name, Link: safeLink(page)}
	if last.SenderID != nil {
		names, err := s.d.Agents.Names(ctx, []uuid.UUID{*last.SenderID})
		if err != nil {
			return nil, err
		}
		e.AgentName = names[*last.SenderID]
	}
	return e, nil
}

func ignoreMissing(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	return err
}

// safeLink keeps a page address only when it is an http(s) URL; the visitor's browser
// sent it, so anything else is dropped.
func safeLink(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	return u.String()
}
