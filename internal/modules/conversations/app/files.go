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
	// ProviderMessageID is set once the file was sent, so a retry skips it.
	ProviderMessageID string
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
	// Incoming records the files of a message of the contact and queues their download.
	Incoming(ctx context.Context, in IncomingFiles) error
	// Of returns the files of a message, in order.
	Of(ctx context.Context, tenant, message uuid.UUID) ([]File, error)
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
	files, err := s.d.Files.Link(ctx, a.TenantID, m.ConversationID, m.ID, a.UserID, ids)
	if err != nil {
		return err
	}
	if caps != nil && caps.FileFits != nil {
		for _, f := range files {
			if !caps.FileFits(f.ContentType, f.Size) {
				return domain.ErrAttachmentNotSupported
			}
		}
	}
	if len(files) == 0 || m.ContentType == domain.ContentTemplate {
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
