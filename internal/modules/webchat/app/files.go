package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
)

// filesOn says whether the visitor of the scope may attach files: the widget allows it and
// a storage is configured.
func (s *Service) filesOn(sc *scope) bool {
	return sc.settings.AllowAttachments && s.d.Files != nil && s.d.Files.Enabled()
}

// UploadScope is where a visitor's upload goes: the company and the visitor it is tied to
// until a message carries it, and the kinds the inbox takes.
type UploadScope struct {
	TenantID, VisitorID uuid.UUID
	Accept              []string
}

// Uploader checks that the visitor may attach a file now (spec 0029 §4) and says where the
// upload goes. domain.ErrAttachmentsDisabled when the widget does not allow it.
func (s *Service) Uploader(ctx context.Context, c Caller) (UploadScope, error) {
	var out UploadScope
	err := s.visit(ctx, c, func(_ context.Context, sc *scope) error {
		if err := sc.requireIdentity(); err != nil {
			return err
		}
		if !s.filesOn(sc) {
			return domain.ErrAttachmentsDisabled
		}
		out = UploadScope{TenantID: sc.widget.TenantID, VisitorID: sc.visitor.ID, Accept: append([]string{}, sc.inbox.FileKinds...)}
		return nil
	})
	return out, err
}

// FileRef is what the widget needs of a file to decide whether its visitor may open it.
type FileRef struct {
	MessageID, VisitorID *uuid.UUID
}

// ReadScope is the company of a visitor and the check of each file it asks for.
type ReadScope struct {
	TenantID uuid.UUID
	// Check runs in a transaction of the company; domain.ErrNotFound hides a file the
	// visitor may not see.
	Check func(ctx context.Context, f FileRef) error
}

// Reader returns what a download of the visitor needs: a file of a message it sees (never
// a note, never another contact's) or one of its own uploads not sent yet.
func (s *Service) Reader(ctx context.Context, c Caller) (ReadScope, error) {
	var out ReadScope
	err := s.visit(ctx, c, func(_ context.Context, sc *scope) error {
		if err := sc.requireIdentity(); err != nil {
			return err
		}
		inbox, visitor, contact := sc.inbox.ID, sc.visitor.ID, sc.visitor.ContactID
		out = ReadScope{TenantID: sc.widget.TenantID, Check: func(ctx context.Context, f FileRef) error {
			if f.MessageID == nil {
				if f.VisitorID != nil && *f.VisitorID == visitor {
					return nil
				}
				return domain.ErrNotFound
			}
			if contact == nil {
				return domain.ErrNotFound
			}
			return s.d.Conversations.Visible(ctx, inbox, *contact, *f.MessageID)
		}}
		return nil
	})
	return out, err
}
