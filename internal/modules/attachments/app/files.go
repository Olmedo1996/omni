package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// UploadInput is one file an agent or a visitor uploads before sending it.
type UploadInput struct {
	TenantID uuid.UUID
	// ByType is domain.ByUser or domain.ByVisitor, ByID the person.
	ByType string
	ByID   uuid.UUID
	// ConversationID is the conversation of the upload; a visitor without a conversation
	// yet gives VisitorID only.
	ConversationID *uuid.UUID
	VisitorID      *uuid.UUID
	// Accept is the kinds the inbox takes from customers (spec 0029 §5.14); nil takes all.
	Accept   []domain.Kind
	Filename string
	Body     io.Reader
	// Check runs in a transaction of the company before the file is read, and confirms
	// the person may add files there; its error is returned as is.
	Check func(ctx context.Context) error
}

// Upload checks a file, stores it and records it as a ready upload without a message.
func (s *Service) Upload(ctx context.Context, in UploadInput) (domain.Attachment, error) {
	ctx = ptenancy.WithTenantID(ctx, in.TenantID)
	if in.Check != nil {
		if err := s.d.Tx.WithTenant(ctx, in.Check); err != nil {
			return domain.Attachment{}, err
		}
	}
	if s.d.Store == nil {
		return domain.Attachment{}, domain.ErrStorageUnavailable
	}
	sp, err := spool(in.Body, s.d.TempDir, s.d.MaxBytes)
	if err != nil {
		return domain.Attachment{}, err
	}
	defer sp.Close()
	name := domain.SanitizeFilename(in.Filename)
	ct, kind, err := Detect(sp.head, name)
	if err != nil {
		return domain.Attachment{}, err
	}
	if name == "" {
		name = domain.DefaultFilename(kind, ct)
	}
	if in.Accept != nil && !slices.Contains(in.Accept, kind) {
		s.m.Rejected(ctx, kind)
		return domain.Attachment{}, domain.ErrKindNotAccepted
	}
	now := s.d.Clock.Now()
	by := in.ByID
	a := domain.Attachment{
		ID: s.d.IDs.New(), TenantID: in.TenantID, ConversationID: in.ConversationID, VisitorID: in.VisitorID,
		UploadedByType: in.ByType, UploadedByID: &by, Kind: kind, Filename: name, ContentType: ct,
		SizeBytes: sp.size, SHA256: sp.sum, Status: domain.StatusReady, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.d.Store.Put(ctx, a.Key(), sp.f, sp.size, ct); err != nil {
		s.d.Logger.WarnContext(ctx, "attachment upload to storage failed",
			slog.String("attachment_id", a.ID.String()), slog.Any("error", err))
		return domain.Attachment{}, domain.ErrStorageUnavailable
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		a, err = s.d.Repo.Insert(ctx, a)
		return err
	})
	if err != nil {
		if derr := s.d.Store.Delete(context.WithoutCancel(ctx), a.Key()); derr != nil {
			s.d.Logger.WarnContext(ctx, "orphan attachment left in storage",
				slog.String("attachment_id", a.ID.String()), slog.Any("error", derr))
		}
		return domain.Attachment{}, err
	}
	s.m.Uploaded(ctx, in.ByType, kind, sp.size)
	s.d.Logger.InfoContext(ctx, "attachment uploaded", slog.String("attachment_id", a.ID.String()),
		slog.String("kind", string(kind)), slog.String("content_type", ct), slog.Int64("size", sp.size))
	return a, nil
}

// LinkInput ties uploads to a new message.
type LinkInput struct {
	TenantID, MessageID, ConversationID uuid.UUID
	ByType                              string
	ByID                                uuid.UUID
	VisitorID                           *uuid.UUID
	IDs                                 []uuid.UUID
}

// Link ties the uploads to the message, in the transaction of ctx, in the order given, and
// returns them. Every one must be a ready upload of the same person for this conversation
// (or this visitor) not tied yet: otherwise domain.ErrNotAvailable, and the caller rolls
// back.
func (s *Service) Link(ctx context.Context, in LinkInput) ([]domain.Attachment, error) {
	if len(in.IDs) == 0 {
		return nil, nil
	}
	if len(in.IDs) > domain.MaxPerMessage {
		return nil, domain.ErrTooMany
	}
	seen := make(map[uuid.UUID]bool, len(in.IDs))
	for _, id := range in.IDs {
		if seen[id] {
			return nil, domain.ErrNotAvailable
		}
		seen[id] = true
	}
	got, err := s.d.Repo.Link(ctx, LinkParams{
		TenantID: in.TenantID, MessageID: in.MessageID, ConversationID: in.ConversationID,
		ByType: in.ByType, ByID: in.ByID, VisitorID: in.VisitorID, IDs: in.IDs, Now: s.d.Clock.Now(),
	})
	if err != nil {
		return nil, err
	}
	if len(got) != len(in.IDs) {
		return nil, domain.ErrNotAvailable
	}
	out, err := s.d.Repo.ListByMessages(ctx, in.TenantID, []uuid.UUID{in.MessageID})
	if err != nil || s.d.Ready == nil {
		return out, err
	}
	for _, a := range out {
		if a.Status == domain.StatusReady {
			if err := s.d.Ready(ctx, a); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// IncomingFile is a file a customer sent through a provider.
type IncomingFile struct {
	// Ref is the provider's id of the file (Meta media id, Telegram file_id).
	Ref string
	// Filename, ContentType and Size as the provider declares them; any may be empty.
	Filename    string
	ContentType string
	Size        int64
	// Class is the provider's own class of the file (image, audio, voice, video,
	// document, sticker, animation), the fallback when ContentType says nothing.
	Class string
}

// IncomingInput is the files of a message that just arrived.
type IncomingInput struct {
	TenantID, ConversationID, MessageID, ConnectionID uuid.UUID
	Files                                             []IncomingFile
	// Accept is what the inbox takes (spec 0029 §5.14).
	Accept []domain.Kind
	// ProviderMaxBytes is what the provider lets us download (Telegram: 20 MB); 0 is none.
	ProviderMaxBytes int64
}

// CreateIncoming records the files of an incoming message, in the transaction of ctx, and
// queues the download of each one Omni takes. A file of a kind the inbox does not take, or
// declared over the limit, is recorded as failed and never downloaded. Only the first
// domain.MaxPerMessage files are kept.
func (s *Service) CreateIncoming(ctx context.Context, in IncomingInput) ([]domain.Attachment, error) {
	files := in.Files
	if len(files) > domain.MaxPerMessage {
		files = files[:domain.MaxPerMessage]
	}
	limit := s.d.MaxBytes
	if in.ProviderMaxBytes > 0 && in.ProviderMaxBytes < limit {
		limit = in.ProviderMaxBytes
	}
	now := s.d.Clock.Now()
	out := make([]domain.Attachment, 0, len(files))
	for i, f := range files {
		kind := domain.KindOfDeclared(f.ContentType, f.Class)
		conv, msg, pos, ref := in.ConversationID, in.MessageID, i, f.Ref
		ct := f.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		a := domain.Attachment{
			ID: s.d.IDs.New(), TenantID: in.TenantID, ConversationID: &conv, MessageID: &msg, Position: &pos,
			UploadedByType: domain.ByProvider, Kind: kind, Filename: domain.SanitizeFilename(f.Filename),
			ContentType: ct, SizeBytes: max(f.Size, 0), Status: domain.StatusPending, ProviderMediaRef: &ref,
			CreatedAt: now, UpdatedAt: now,
		}
		switch {
		case s.d.Store == nil:
			a.Status, a.FailureReason = domain.StatusFailed, ptr(domain.ReasonUnavailable)
		case in.Accept != nil && !slices.Contains(in.Accept, kind):
			a.Status, a.FailureReason = domain.StatusFailed, ptr(domain.ReasonKindNotAccepted)
			s.m.Rejected(ctx, kind)
		case f.Size > limit:
			a.Status, a.FailureReason = domain.StatusFailed, ptr(domain.ReasonTooLarge)
		}
		a, err := s.d.Repo.Insert(ctx, a)
		if err != nil {
			return nil, err
		}
		if a.Status == domain.StatusPending {
			if err := s.d.Jobs.Fetch(ctx, in.TenantID, a.ID, in.ConnectionID, in.Accept); err != nil {
				return nil, err
			}
		}
		out = append(out, a)
	}
	return out, nil
}

// ForMessages returns the attachments of the messages, in the transaction of ctx, by
// message and in order.
func (s *Service) ForMessages(ctx context.Context, tenant uuid.UUID, messages []uuid.UUID) (map[uuid.UUID][]domain.Attachment, error) {
	out := map[uuid.UUID][]domain.Attachment{}
	if len(messages) == 0 {
		return out, nil
	}
	list, err := s.d.Repo.ListByMessages(ctx, tenant, messages)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		if a.MessageID != nil {
			out[*a.MessageID] = append(out[*a.MessageID], a)
		}
	}
	return out, nil
}

// RemoveForMessage deletes the files of a message the team took back (spec 0055), in the
// transaction of ctx; they leave the storage like every deleted file.
func (s *Service) RemoveForMessage(ctx context.Context, tenant, message uuid.UUID) error {
	return s.d.Repo.DeleteForMessage(ctx, tenant, message)
}

// RemoveFiles deletes files of a message a person hid by hand (spec 0066 §4.5), in the
// transaction of ctx, and returns how many were the message's. What the AI read of them goes too.
func (s *Service) RemoveFiles(ctx context.Context, tenant, message uuid.UUID, ids []uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	return s.d.Repo.DeleteFilesOfMessage(ctx, tenant, message, ids)
}

// Content is how to answer a download: a link to the public endpoint, or the file.
type Content struct {
	Attachment domain.Attachment
	// URL is set when the download redirects to a presigned link.
	URL         string
	Object      *Object
	Disposition string
}

// Open prepares the download of an attachment. check runs in the transaction that reads it
// and says whether the person may see it (its error is returned as is; domain.ErrNotFound
// hides that it exists). rng is the HTTP Range header or "".
func (s *Service) Open(ctx context.Context, tenant, id uuid.UUID, rng string, check func(ctx context.Context, a domain.Attachment) error) (Content, error) {
	ctx = ptenancy.WithTenantID(ctx, tenant)
	var a domain.Attachment
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if a, err = s.d.Repo.Get(ctx, tenant, id); err != nil {
			return err
		}
		if check != nil {
			return check(ctx, a)
		}
		return nil
	})
	if err != nil {
		return Content{}, err
	}
	if a.Status != domain.StatusReady {
		return Content{}, domain.ErrNotReady
	}
	if s.d.Store == nil {
		return Content{}, domain.ErrStorageUnavailable
	}
	c := Content{Attachment: a, Disposition: a.ContentDisposition()}
	if rng == "" && s.d.Store.CanPresign() {
		c.URL, err = s.d.Store.PresignGet(ctx, a.Key(), a.ContentType, c.Disposition, domain.LinkFor)
		if err == nil {
			return c, nil
		}
		s.d.Logger.WarnContext(ctx, "attachment link could not be signed",
			slog.String("attachment_id", a.ID.String()), slog.Any("error", err))
	}
	o, err := s.d.Store.Get(ctx, a.Key(), rng)
	if err != nil {
		return Content{}, storageErr(err)
	}
	c.Object = &o
	return c, nil
}

// Get is an attachment of the company, in the transaction of ctx.
func (s *Service) Get(ctx context.Context, tenant, id uuid.UUID) (domain.Attachment, error) {
	return s.d.Repo.Get(ctx, tenant, id)
}

// Read gives a ready attachment and its whole file, for sending it to a provider. It runs
// outside any transaction of the caller.
func (s *Service) Read(ctx context.Context, tenant, id uuid.UUID) (domain.Attachment, Object, error) {
	ctx = ptenancy.WithTenantID(ctx, tenant)
	var a domain.Attachment
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		a, err = s.d.Repo.Get(ctx, tenant, id)
		return err
	})
	if err != nil {
		return domain.Attachment{}, Object{}, err
	}
	if a.Status != domain.StatusReady {
		return domain.Attachment{}, Object{}, domain.ErrNotReady
	}
	if s.d.Store == nil {
		return domain.Attachment{}, Object{}, domain.ErrStorageUnavailable
	}
	o, err := s.d.Store.Get(ctx, a.Key(), "")
	if err != nil {
		return domain.Attachment{}, Object{}, storageErr(err)
	}
	return a, o, nil
}

// MarkSent keeps the provider's id of a file that was sent, so a retry of the delivery
// skips it (spec 0029 §6).
func (s *Service) MarkSent(ctx context.Context, tenant, id uuid.UUID, providerMessageID string) error {
	ctx = ptenancy.WithTenantID(ctx, tenant)
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		return s.d.Repo.SetProviderMessageID(ctx, tenant, id, providerMessageID, s.d.Clock.Now())
	})
}

// IsSentFile reports, in the transaction of ctx, whether a file was sent with that provider
// message id (a state report for a file other than the first of a message).
func (s *Service) IsSentFile(ctx context.Context, tenant uuid.UUID, providerMessageID string) (bool, error) {
	if providerMessageID == "" {
		return false, nil
	}
	return s.d.Repo.SentFileExists(ctx, tenant, providerMessageID)
}

// storageErr keeps domain.ErrNotFound and turns anything else into ErrStorageUnavailable.
func storageErr(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ErrNotFound
	}
	return errors.Join(domain.ErrStorageUnavailable, err)
}

func ptr[T any](v T) *T { return &v }
