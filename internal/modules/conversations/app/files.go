package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// File is a file of a message as conversations sees it (spec 0029).
type File struct {
	ID          uuid.UUID
	Kind        string // image | audio | video | document | archive
	Filename    string
	ContentType string
	Size        int64
	// Status is pending, ready or failed; FailureReason says why a file failed.
	Status, FailureReason string
	// ProviderMessageID is set once the file was sent, so a retry skips it.
	ProviderMessageID string
}

func (f File) attachment() domain.Attachment {
	return domain.Attachment{
		ID: f.ID, Kind: f.Kind, Filename: f.Filename, ContentType: f.ContentType, Size: f.Size,
		Status: f.Status, FailureReason: f.FailureReason,
	}
}

// IncomingFile is a file a contact sent, as the provider declares it.
type IncomingFile struct {
	Ref, Filename, ContentType, Class string
	Size                              int64
}

// IncomingFiles is the files of a message that just arrived.
type IncomingFiles struct {
	TenantID, ConversationID, MessageID, ConnectionID uuid.UUID
	Files                                             []IncomingFile
	// Accept is the kinds the inbox takes; ProviderMaxBytes what the provider hands out (0: no limit).
	Accept           []string
	ProviderMaxBytes int64
}

// Files is what conversations needs of the attachments module, in the transaction of ctx.
type Files interface {
	// Link ties the agent's uploads to the message, in order, and returns them.
	// domain.ErrAttachmentNotAvailable when one is not a ready upload of theirs for the
	// conversation.
	Link(ctx context.Context, tenant, conversation, message, user uuid.UUID, ids []uuid.UUID) ([]File, error)
	// LinkVisitor does the same with the uploads of a web widget visitor.
	LinkVisitor(ctx context.Context, tenant, conversation, message, visitor uuid.UUID, ids []uuid.UUID) ([]File, error)
	// Incoming records the files of a message of the contact and queues their download.
	Incoming(ctx context.Context, in IncomingFiles) error
	// ForMessages returns the files of each message, in order.
	ForMessages(ctx context.Context, tenant uuid.UUID, messages []uuid.UUID) (map[uuid.UUID][]File, error)
	// RemoveForMessage deletes the files of a message the team took back (spec 0055); they
	// leave the storage like every deleted file.
	RemoveForMessage(ctx context.Context, tenant, message uuid.UUID) error
	// RemoveFiles deletes files of a message a person hid by hand (spec 0066 §4.5) with what
	// the AI read of them, and returns how many were the message's.
	RemoveFiles(ctx context.Context, tenant, message uuid.UUID, ids []uuid.UUID) (int64, error)
}

// UseFiles connects the attachments module (spec 0029).
func (s *Service) UseFiles(f Files) { s.d.Files = f }

// linkFiles ties the uploads to a just stored message and gives it the content type of its
// first file. It checks, for a message to the contact, that the channel can send each one.
func (s *Service) linkFiles(ctx context.Context, a Actor, m *domain.Message, ids []uuid.UUID, caps *ChannelCaps) error {
	if len(ids) == 0 {
		return nil
	}
	if s.d.Files == nil {
		return domain.ErrAttachmentNotAvailable
	}
	owner := a.UserID
	if a.Rule != nil && a.Rule.FilesOf != uuid.Nil {
		owner = a.Rule.FilesOf
	}
	files, err := s.d.Files.Link(ctx, a.TenantID, m.ConversationID, m.ID, owner, ids)
	if err != nil {
		return err
	}
	if caps != nil && caps.FileFits != nil {
		for _, f := range files {
			if !caps.FileFits(f.ContentType, f.Size) {
				return &domain.AttachmentNotSupportedError{ID: f.ID}
			}
		}
	}
	if len(files) == 0 || m.ContentType == domain.ContentTemplate {
		return nil
	}
	m.ContentType = domain.FileContent(files[0].Kind)
	return s.d.Messages.SetContentType(ctx, m.ID, m.ContentType, m.UpdatedAt)
}

// linkUploads ties a widget visitor's uploads to their just stored message and gives it the
// content type of its first file, in the transaction of ctx.
func (s *Service) linkUploads(ctx context.Context, m *domain.Message, in IncomingMessage) error {
	if len(in.Uploads) == 0 {
		return nil
	}
	if s.d.Files == nil {
		return domain.ErrAttachmentNotAvailable
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	files, err := s.d.Files.LinkVisitor(ctx, tenant, m.ConversationID, m.ID, in.Visitor, in.Uploads)
	if err != nil {
		return err
	}
	m.Attachments = make([]domain.Attachment, 0, len(files))
	for _, f := range files {
		m.Attachments = append(m.Attachments, f.attachment())
	}
	if len(files) == 0 || m.ContentType != domain.ContentText {
		return nil
	}
	m.ContentType = domain.FileContent(files[0].Kind)
	return s.d.Messages.SetContentType(ctx, m.ID, m.ContentType, m.UpdatedAt)
}

// recordFiles records the files of a message of the contact, in the transaction of ctx.
// Without the attachments module they are dropped: the message still shows what it held.
func (s *Service) recordFiles(ctx context.Context, m domain.Message, in IncomingMessage) error {
	if len(in.Files) == 0 || s.d.Files == nil {
		return nil
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	var limit int64
	if s.d.Channels != nil {
		_, provider, err := s.d.Inboxes.Channel(ctx, in.Inbox)
		if err != nil {
			return err
		}
		limit = s.caps(provider).MaxDownloadBytes
	}
	return s.d.Files.Incoming(ctx, IncomingFiles{
		TenantID: tenant, ConversationID: m.ConversationID, MessageID: m.ID, ConnectionID: in.Connection,
		Files: in.Files, Accept: in.Accept, ProviderMaxBytes: limit,
	})
}

// MessageChanged announces, in the transaction of ctx, that a message changed outside this
// module (one of its files was downloaded or failed).
func (s *Service) MessageChanged(ctx context.Context, message uuid.UUID) error {
	return s.announceStored(ctx, message)
}

// withFiles fills the attachments of the messages, in the transaction of ctx.
func (s *Service) withFiles(ctx context.Context, tenant uuid.UUID, list []domain.Message) error {
	if err := s.withQuotes(ctx, list); err != nil {
		return err
	}
	if err := s.withEmails(ctx, list); err != nil {
		return err
	}
	if err := s.withComments(ctx, list); err != nil {
		return err
	}
	if err := s.withOptions(ctx, list); err != nil {
		return err
	}
	if err := s.withReactions(ctx, list); err != nil {
		return err
	}
	if s.d.Files == nil || len(list) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(list))
	for i, m := range list {
		ids[i] = m.ID
	}
	byMessage, err := s.d.Files.ForMessages(ctx, tenant, ids)
	if err != nil {
		return err
	}
	for i := range list {
		m := &list[i]
		files := byMessage[m.ID]
		if len(files) == 0 {
			continue
		}
		atts := make([]domain.Attachment, 0, len(files))
		for _, f := range files {
			atts = append(atts, f.attachment())
		}
		m.Attachments = atts
	}
	return nil
}

// withFile fills the attachments of one message.
func (s *Service) withFile(ctx context.Context, tenant uuid.UUID, m *domain.Message) error {
	list := []domain.Message{*m}
	if err := s.withFiles(ctx, tenant, list); err != nil {
		return err
	}
	*m = list[0]
	return nil
}

// Access confirms that the person of ctx may read the conversation (or, with write, write
// in it) and returns who they are. domain.ErrNotFound when they may not see it. Used by the
// attachments module before an upload and before a download (spec 0029 §3).
func (s *Service) Access(ctx context.Context, conversation uuid.UUID, write bool) (Actor, error) {
	auth := s.d.Auth.Read
	if write {
		auth = s.d.Auth.Write
	}
	a, err := auth(ctx)
	if err != nil {
		return Actor{}, err
	}
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, conversation)
		if err != nil {
			return err
		}
		return s.visible(ctx, a, c)
	})
	return a, err
}
