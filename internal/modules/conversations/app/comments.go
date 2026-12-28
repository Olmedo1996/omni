package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Public comments of posts (spec 0061): each comment is answered in public, by one private
// message, or hidden, from its own box and never from the composer.

// CommentDelivery is what an answer to a comment needs at the provider: the comment's id
// there, and whether the answer is the private message.
type CommentDelivery struct {
	Ref     string
	Private bool
}

// CommentDeliverer is a Deliverer that can also answer comments. A private reply returns
// the id of the comment's author in direct messages, if the provider gives it, so that
// their answer reaches the same contact.
type CommentDeliverer interface {
	DeliverComment(ctx context.Context, r DeliveryRequest) (providerMessageID, recipient string, err error)
}

// CommentModerator hides a comment on its post, or shows it again (network: never inside
// a transaction). A refusal that retrying cannot fix wraps domain.ErrPermanentDelivery.
type CommentModerator interface {
	HideComment(ctx context.Context, connection uuid.UUID, provider, ref string, hidden bool) error
}

// IdentityLinker gives a contact another identity on a connection, unless that identity
// already belongs to someone (then nothing changes). Contacts may implement it.
type IdentityLinker interface {
	LinkIdentity(ctx context.Context, contact, connection uuid.UUID, ref string) error
}

// ErrCommentRejected says the provider refused to hide or show the comment (it was deleted,
// or the app lacks the permission).
var ErrCommentRejected = errors.New("conversations: the provider refused the change to the comment")

// CommentReplyInput is an answer of a person to a comment.
type CommentReplyInput struct {
	// Kind is domain.CommentReplyPublic or domain.CommentReplyPrivate.
	Kind            string
	Body            string
	ClientMessageID string
}

// ReplyComment answers a comment of the conversation in public or by its one private
// message, and queues it to go out. The same client id returns the first answer with
// created=false. A public answer does not depend on the reply window of direct messages;
// the private one only on the days since the comment.
func (s *Service) ReplyComment(ctx context.Context, conversation, comment uuid.UUID, in CommentReplyInput) (m domain.Message, created bool, err error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return m, false, err
	}
	if in.Kind != domain.CommentReplyPublic && in.Kind != domain.CommentReplyPrivate {
		return m, false, domain.ErrInvalidMessage
	}
	if domain.ValidateClientID(in.ClientMessageID) != nil || domain.ValidateCommentReply(in.Body, in.Kind) != nil {
		return m, false, domain.ErrInvalidMessage
	}
	ctx = ctxTenant(ctx, a)
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		prev, err := s.d.Messages.ByClientID(ctx, conversation, in.ClientMessageID)
		switch {
		case err == nil:
			m = prev
			return s.withFile(ctx, a.TenantID, &m)
		case !errors.Is(err, domain.ErrNotFound):
			return err
		}
		q, cm, err := s.commentOf(ctx, conversation, comment)
		if err != nil {
			return err
		}
		if err := s.canAnswerComment(ctx, a, c); err != nil {
			return err
		}
		now := s.d.Clock.Now()
		if in.Kind == domain.CommentReplyPrivate {
			if err := cm.CheckPrivateReply(q.CreatedAt, now); err != nil {
				return err
			}
		}
		seq, err := s.d.Messages.AllocateSeq(ctx, conversation, false, now)
		if err != nil {
			return err
		}
		cid, kind, who := in.ClientMessageID, in.Kind, a.who()
		msg := domain.Message{
			ID: s.d.IDs.New(), ConversationID: conversation, Seq: seq, Direction: domain.DirectionOutgoing, Kind: domain.KindMessage,
			Body: in.Body, Format: domain.FormatText, SenderType: who.Type, SenderID: who.ID, SenderLabel: who.Label,
			ClientMessageID: &cid, Delivery: domain.DeliveryPending, CreatedAt: now, UpdatedAt: now,
			ReplyToID: &q.ID, CommentReply: &kind,
		}
		if err := s.redactMessage(ctx, &msg, nil); err != nil {
			return err
		}
		m, err = s.d.Messages.Insert(ctx, msg)
		if err != nil {
			return err
		}
		if in.Kind == domain.CommentReplyPrivate {
			// The row lock already queues two answers; the unique column is the safety net.
			ok, err := s.d.Messages.ClaimPrivateReply(ctx, q.ID, m.ID)
			if err != nil {
				return err
			}
			if !ok {
				return domain.ErrPrivateReplyUsed // rolls back the answer
			}
		}
		created = true
		if err := s.d.Repo.SetLastMessage(ctx, conversation, domain.MessagePreview(m.Body, m.ContentType), string(domain.DirectionOutgoing), who.Type == domain.ActorUser, now); err != nil {
			return err
		}
		if err := s.announce(ctx, NoticeMessageCreated, c, &m); err != nil {
			return err
		}
		if in.Kind == domain.CommentReplyPrivate {
			if err := s.announce(ctx, NoticeMessageUpdated, c, &q); err != nil {
				return err
			}
		}
		if err := s.d.Enqueuer.EnqueueDelivery(ctx, a.TenantID, m.ID); err != nil {
			return err
		}
		return s.withFile(ctx, a.TenantID, &m)
	})
	if err == nil {
		observeComment(ctx, "reply_"+in.Kind)
	}
	return m, created, err
}

// commentOf reads, for update, a comment of the contact in the conversation.
func (s *Service) commentOf(ctx context.Context, conversation, id uuid.UUID) (domain.Message, domain.Comment, error) {
	q, err := s.d.Messages.Get(ctx, id)
	switch {
	case err != nil:
		return q, domain.Comment{}, err
	case q.ConversationID != conversation:
		return q, domain.Comment{}, domain.ErrNotFound
	case q.ContentType != domain.ContentComment || q.Direction != domain.DirectionIncoming || q.DeletedAt != nil:
		return q, domain.Comment{}, domain.ErrNotAComment
	}
	cm, err := s.d.Messages.LockComment(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return q, cm, domain.ErrNotAComment
	}
	return q, cm, err
}

// canAnswerComment checks what any answer to the contact needs: the conversation is
// active, the contact writable and the reply policy allows the person.
func (s *Service) canAnswerComment(ctx context.Context, a Actor, c domain.Conversation) error {
	if !c.Status.Active() {
		return domain.ErrConversationResolved
	}
	ok, err := s.d.Contacts.Writable(ctx, c.ContactID)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrContactBlocked
	}
	only, err := s.d.Inboxes.AssigneeOnly(ctx, c.InboxID)
	if err != nil {
		return err
	}
	if only && (c.AssigneeID == nil || *c.AssigneeID != a.UserID) {
		return domain.ErrNotAssignee
	}
	return nil
}

// SetCommentHidden hides a comment of the conversation on its post, or shows it again.
// Asking for the state it already has changes nothing and calls no provider.
func (s *Service) SetCommentHidden(ctx context.Context, conversation, comment uuid.UUID, hidden bool) (domain.Message, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	ctx = ctxTenant(ctx, a)
	var (
		q             domain.Message
		same          bool
		conn          uuid.UUID
		provider, ref string
	)
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		var cm domain.Comment
		if q, cm, err = s.commentOf(ctx, conversation, comment); err != nil {
			return err
		}
		if same = cm.Hidden == hidden; same {
			return s.withFile(ctx, a.TenantID, &q)
		}
		if q.ProviderMessageID == nil || q.ConnectionID == nil {
			return domain.ErrNotAComment
		}
		ref, conn = *q.ProviderMessageID, *q.ConnectionID
		_, provider, err = s.d.Inboxes.Channel(ctx, c.InboxID)
		return err
	})
	if err != nil || same {
		return q, err
	}
	mod, ok := s.d.Deliverer.(CommentModerator)
	if !ok {
		return q, domain.ErrCapabilityUnsupported
	}
	if err := mod.HideComment(ctx, conn, provider, ref, hidden); err != nil { // network: no transaction open
		if errors.Is(err, domain.ErrPermanentDelivery) {
			return q, ErrCommentRejected
		}
		return q, fmt.Errorf("%w: %w", domain.ErrProviderUnavailable, err)
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Messages.SetCommentHidden(ctx, comment, hidden); err != nil {
			return err
		}
		if q, err = s.d.Messages.Get(ctx, comment); err != nil {
			return err
		}
		if err := s.withFile(ctx, a.TenantID, &q); err != nil {
			return err
		}
		return s.announceMessage(ctx, NoticeMessageUpdated, q)
	})
	if err == nil {
		observeComment(ctx, map[bool]string{true: "hidden", false: "shown"}[hidden])
	}
	return q, err
}

// withComments fills the post side of the messages that are comments.
func (s *Service) withComments(ctx context.Context, list []domain.Message) error {
	var ids []uuid.UUID
	for _, m := range list {
		if m.ContentType == domain.ContentComment {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	byID, err := s.d.Messages.CommentsFor(ctx, ids)
	if err != nil {
		return err
	}
	for i := range list {
		if c, ok := byID[list[i].ID]; ok {
			list[i].Comment = &c
		}
	}
	return nil
}

// commentDelivery is what the provider needs to send an answer to a comment: the
// comment's provider id. nil when m answers no comment.
func (s *Service) commentDelivery(ctx context.Context, m domain.Message) (*CommentDelivery, error) {
	if m.CommentReply == nil || m.ReplyToID == nil {
		return nil, nil
	}
	q, err := s.d.Messages.Get(ctx, *m.ReplyToID)
	if errors.Is(err, domain.ErrNotFound) {
		return &CommentDelivery{Private: *m.CommentReply == domain.CommentReplyPrivate}, nil
	}
	if err != nil {
		return nil, err
	}
	d := &CommentDelivery{Private: *m.CommentReply == domain.CommentReplyPrivate}
	if q.ProviderMessageID != nil {
		d.Ref = *q.ProviderMessageID
	}
	return d, nil
}
