package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/attachments"
	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/email"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/modules/webchat"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/storage"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// buildAttachments creates the attachments module (spec 0029). Without a bucket
// (S3_BUCKET) it has no store: uploads answer 503 and incoming files end as unavailable.
func buildAttachments(cfg config.Config, pool *pgxpool.Pool, inserter *jobs.Client, logger *slog.Logger) (*attachments.Module, error) {
	d := attachments.Deps{Pool: pool, Logger: logger, MaxBytes: cfg.Storage.MaxBytes,
		Secret: cfg.Auth.Secret, PublicURL: strings.TrimSuffix(cfg.Auth.PublicOrigin(), "/")}
	if inserter != nil {
		d.Jobs = inserter
	}
	if cfg.Storage.Configured() {
		s, err := storage.New(storage.FromConfig(cfg.Storage))
		if err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
		d.Store = s
	}
	return attachments.New(d), nil
}

// wireAttachments connects attachments with conversations and the providers, both ways.
func wireAttachments(att *attachments.Module, conv *conversations.Module, integ *integrations.Module, cfg config.Config) {
	att.UseNotifier(attachmentNotifier{conversations: conv})
	att.UseFetcher(attachmentFetcher{
		integrations: integ, maxBytes: att.MaxBytes(), graph: graphClient(cfg), telegram: telegramClient(cfg), meta: metaClient(cfg), email: emailNetwork(cfg),
		tokens: newEmailTokens(cfg, integ),
	})
	conv.UseFiles(conversationFiles{attachments: att})
}

// conversationFiles is what conversations needs of attachments, in its transaction.
type conversationFiles struct{ attachments *attachments.Module }

var _ conversations.Files = conversationFiles{}

func (f conversationFiles) Link(ctx context.Context, tenant, conversation, message, user uuid.UUID, ids []uuid.UUID) ([]conversations.File, error) {
	got, err := f.attachments.Link(ctx, attachments.LinkInput{
		TenantID: tenant, MessageID: message, ConversationID: conversation, ByType: attachments.ByUser, ByID: user, IDs: ids,
	})
	switch {
	case errors.Is(err, attachments.ErrNotAvailable), errors.Is(err, attachments.ErrTooMany):
		return nil, conversations.ErrAttachmentNotAvailable
	case err != nil:
		return nil, err
	}
	return toFiles(got), nil
}

func (f conversationFiles) LinkVisitor(ctx context.Context, tenant, conversation, message, visitor uuid.UUID, ids []uuid.UUID) ([]conversations.File, error) {
	v := visitor
	got, err := f.attachments.Link(ctx, attachments.LinkInput{
		TenantID: tenant, MessageID: message, ConversationID: conversation, ByType: attachments.ByVisitor, ByID: visitor,
		VisitorID: &v, IDs: ids,
	})
	switch {
	case errors.Is(err, attachments.ErrNotAvailable), errors.Is(err, attachments.ErrTooMany):
		return nil, conversations.ErrAttachmentNotAvailable
	case err != nil:
		return nil, err
	}
	return toFiles(got), nil
}

func (f conversationFiles) Incoming(ctx context.Context, in conversations.IncomingFiles) error {
	files := make([]attachments.IncomingFile, len(in.Files))
	for i, x := range in.Files {
		files[i] = attachments.IncomingFile{Ref: x.Ref, Filename: x.Filename, ContentType: x.ContentType, Size: x.Size, Class: x.Class}
	}
	var accept []attachments.Kind
	if in.Accept != nil {
		accept = make([]attachments.Kind, len(in.Accept))
		for i, k := range in.Accept {
			accept[i] = attachments.Kind(k)
		}
	}
	_, err := f.attachments.CreateIncoming(ctx, attachments.IncomingInput{
		TenantID: in.TenantID, ConversationID: in.ConversationID, MessageID: in.MessageID, ConnectionID: in.ConnectionID,
		Files: files, Accept: accept, ProviderMaxBytes: in.ProviderMaxBytes,
	})
	return err
}

func (f conversationFiles) ForMessages(ctx context.Context, tenant uuid.UUID, messages []uuid.UUID) (map[uuid.UUID][]conversations.File, error) {
	got, err := f.attachments.ForMessages(ctx, tenant, messages)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID][]conversations.File, len(got))
	for id, list := range got {
		out[id] = toFiles(list)
	}
	return out, nil
}

func (f conversationFiles) RemoveForMessage(ctx context.Context, tenant, message uuid.UUID) error {
	return f.attachments.RemoveForMessage(ctx, tenant, message)
}

func (f conversationFiles) RemoveFiles(ctx context.Context, tenant, message uuid.UUID, ids []uuid.UUID) (int64, error) {
	return f.attachments.RemoveFiles(ctx, tenant, message, ids)
}

func toFiles(list []attachments.Attachment) []conversations.File {
	out := make([]conversations.File, len(list))
	for i, a := range list {
		out[i] = conversations.File{
			ID: a.ID, Kind: string(a.Kind), Filename: a.Filename, ContentType: a.ContentType, Size: a.SizeBytes,
			Status: string(a.Status),
		}
		if a.FailureReason != nil {
			out[i].FailureReason = *a.FailureReason
		}
		if a.ProviderMessageID != nil {
			out[i].ProviderMessageID = *a.ProviderMessageID
		}
	}
	return out
}

// attachmentNotifier announces a message whose file was downloaded or failed.
type attachmentNotifier struct{ conversations *conversations.Module }

var _ attachments.Notifier = attachmentNotifier{}

func (n attachmentNotifier) MessageUpdated(ctx context.Context, _, message uuid.UUID) error {
	return n.conversations.MessageChanged(ctx, message)
}

// attachmentFetcher downloads a customer's file from the provider of the connection, with
// the credentials read in a short transaction of its own and the network call outside it.
type attachmentFetcher struct {
	integrations *integrations.Module
	maxBytes     int64
	graph        *whatsapp.Client
	telegram     *telegram.Client
	meta         *meta.Client // spec 0051: files are links Meta signed
	email        email.Network
	tokens       email.Tokens // renews the token of an OAuth mailbox (spec 0044)
}

var _ attachments.Fetcher = attachmentFetcher{}

func (f attachmentFetcher) Fetch(ctx context.Context, connection uuid.UUID, ref string) (attachments.Media, error) {
	s, err := f.integrations.SendingCredentials(ctx, connection)
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return attachments.Media{}, attachments.ErrMediaGone // the connection is gone: so is the file
	case err != nil:
		return attachments.Media{}, err
	}
	var dl channels.Download
	switch s.Connection.Provider {
	case whatsapp.Key:
		dl, err = f.graph.Download(ctx, s.Credentials[whatsapp.FieldAccessToken], ref, f.maxBytes)
	case telegram.Key:
		dl, err = f.telegram.Download(ctx, s.Credentials[telegram.FieldBotToken], ref, f.maxBytes)
	case meta.Messenger, meta.Instagram:
		dl, err = f.meta.Download(ctx, ref, f.maxBytes)
	case email.Key:
		creds := s.Credentials
		if f.tokens != nil {
			if creds, err = f.tokens.Fresh(ctx, connection, s.Connection.Config, creds); err != nil {
				return attachments.Media{}, err
			}
		}
		dl, err = f.email.Download(ctx, email.FromAccount(s.Connection.Config, creds).IMAP, ref, f.maxBytes)
	default:
		return attachments.Media{}, attachments.ErrMediaGone // a provider without files
	}
	var big *channels.MediaTooLargeError
	switch {
	case errors.Is(err, channels.ErrMediaGone):
		return attachments.Media{}, attachments.ErrMediaGone
	case errors.As(err, &big):
		return attachments.Media{}, &attachments.TooLargeError{MaxBytes: big.MaxBytes}
	case err != nil:
		return attachments.Media{}, err
	}
	return attachments.Media{Body: dl.Body, ContentType: dl.MimeType}, nil
}

// fileChannel is how one provider sends the files of a message.
type fileChannel interface {
	// byLink reports whether the provider downloads the file from a shared link (spec 0074)
	// instead of receiving it in the request.
	byLink() bool
	// takesCaption reports whether a file of this type carries the text with it.
	takesCaption(contentType string) bool
	// captionFits reports whether the text fits in a caption.
	captionFits(text string) bool
	sendFile(ctx context.Context, f channels.OutboundFile, caption string) (string, error)
	sendText(ctx context.Context, text string) (string, error)
}

// deliverFiles sends a message with files (spec 0029 §6): one provider message per file,
// in order, the text as the caption of the first file that takes one, or after the files
// when none does or it is too long. A file already sent (a retry) is skipped; each one
// sent is recorded at once so a later failure never sends it twice. It returns the
// provider id of the first file, which becomes the message's own. Errors are the
// provider's, for the caller to classify.
func deliverFiles(ctx context.Context, att *attachments.Module, r conversations.DeliveryRequest, ch fileChannel) (string, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return "", ptenancy.ErrNoTenant
	}
	text := r.Body
	if strings.TrimSpace(text) == "" {
		text = ""
	}
	captionAt := -1
	if text != "" && ch.captionFits(text) {
		for i, f := range r.Files {
			if ch.takesCaption(f.ContentType) {
				captionAt = i
				break
			}
		}
	}
	first := ""
	for i, f := range r.Files {
		id := f.ProviderMessageID
		if id == "" {
			caption := ""
			if i == captionAt {
				caption = text
			}
			var err error
			if id, err = sendStoredFile(ctx, att, tenant, f, caption, ch); err != nil {
				return "", err
			}
		}
		if first == "" {
			first = id
		}
	}
	if text != "" && captionAt < 0 {
		id, err := ch.sendText(ctx, text)
		if err != nil {
			return "", err
		}
		if first == "" {
			first = id
		}
	}
	return first, nil
}

// sendStoredFile reads one file from the bucket, sends it and records its provider id.
func sendStoredFile(ctx context.Context, att *attachments.Module, tenant uuid.UUID, f conversations.File, caption string, ch fileChannel) (string, error) {
	if ch.byLink() {
		return sendSharedFile(ctx, att, tenant, f, caption, ch)
	}
	a, obj, err := att.Read(ctx, tenant, f.ID)
	switch {
	case errors.Is(err, attachments.ErrNotFound), errors.Is(err, attachments.ErrNotReady):
		return "", &conversations.PermanentError{Code: "attachment_unavailable"}
	case err != nil:
		return "", err // the bucket is down: retried
	}
	defer func() { _ = obj.Body.Close() }()
	id, err := ch.sendFile(ctx, channels.OutboundFile{
		Body: io.LimitReader(obj.Body, a.SizeBytes), Filename: a.Filename, MimeType: a.ContentType, Size: a.SizeBytes,
	}, caption)
	if err != nil {
		return "", err
	}
	// A failure here is retried and the file sent again: rare, and better than losing it.
	return id, att.MarkSent(ctx, tenant, f.ID, id)
}

// sendSharedFile sends one file by a shared link that works a few minutes (spec 0074): the
// provider downloads it while the request runs, so nothing is read from the bucket here.
func sendSharedFile(ctx context.Context, att *attachments.Module, tenant uuid.UUID, f conversations.File, caption string, ch fileChannel) (string, error) {
	a, err := att.Ready(ctx, tenant, f.ID)
	switch {
	case errors.Is(err, attachments.ErrNotFound), errors.Is(err, attachments.ErrNotReady):
		return "", &conversations.PermanentError{Code: "attachment_unavailable"}
	case err != nil:
		return "", err
	}
	link, err := att.SharedLink(tenant, a.ID)
	if errors.Is(err, attachments.ErrNoSharing) {
		return "", &conversations.PermanentError{Code: "files_not_shared"}
	} else if err != nil {
		return "", err
	}
	id, err := ch.sendFile(ctx, channels.OutboundFile{URL: link, Filename: a.Filename, MimeType: a.ContentType, Size: a.SizeBytes}, caption)
	if err != nil {
		return "", err
	}
	return id, att.MarkSent(ctx, tenant, f.ID, id)
}

// whatsappFiles sends files through the Cloud API: upload, then a media message.
type whatsappFiles struct {
	sender whatsapp.Sender
	to     string
}

func (whatsappFiles) byLink() bool { return false }

func (w whatsappFiles) takesCaption(ct string) bool {
	return whatsapp.TakesCaption(whatsapp.MediaType(ct))
}

func (whatsappFiles) captionFits(text string) bool {
	return utf8.RuneCountInString(text) <= whatsapp.MaxCaptionLen
}

func (w whatsappFiles) sendFile(ctx context.Context, f channels.OutboundFile, caption string) (string, error) {
	media, err := w.sender.Upload(ctx, f)
	if err != nil {
		return "", err
	}
	return w.sender.SendMedia(ctx, w.to, whatsapp.MediaSend{
		MediaID: media, MediaType: whatsapp.MediaType(f.MimeType), Filename: f.Filename, Caption: caption,
	})
}

func (w whatsappFiles) sendText(ctx context.Context, text string) (string, error) {
	return w.sender.SendText(ctx, w.to, text)
}

// telegramFiles sends files through the Bot API; every kind of file takes a caption.
type telegramFiles struct {
	sender telegram.Sender
	to     string
}

func (telegramFiles) byLink() bool { return false }

func (telegramFiles) takesCaption(string) bool { return true }

func (telegramFiles) captionFits(text string) bool {
	return len(utf16.Encode([]rune(text))) <= telegram.MaxCaptionLen
}

func (t telegramFiles) sendFile(ctx context.Context, f channels.OutboundFile, caption string) (string, error) {
	return t.sender.SendFile(ctx, t.to, f, caption)
}

func (t telegramFiles) sendText(ctx context.Context, text string) (string, error) {
	return t.sender.SendText(ctx, t.to, text)
}

// attachmentAccess checks the agent behind a panel request for the attachments routes.
type attachmentAccess struct{ conversations *conversations.Module }

var _ attachments.Access = attachmentAccess{}

func (a attachmentAccess) Reader(ctx context.Context) (uuid.UUID, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermConversationsRead)
	if err != nil {
		return uuid.Nil, err
	}
	return m.TenantID, nil
}

func (a attachmentAccess) Access(ctx context.Context, conversation uuid.UUID, write bool) (uuid.UUID, uuid.UUID, error) {
	tenant, user, err := a.conversations.Access(ctx, conversation, write)
	if errors.Is(err, conversations.ErrNotFound) {
		return uuid.Nil, uuid.Nil, attachments.ErrNotFound
	}
	return tenant, user, err
}

// widgetFiles reads and serves the files of web widget visitors (spec 0029 §4) with the
// attachments module; the widget decided before who the visitor is and what it may see.
type widgetFiles struct{ attachments *attachments.Module }

var _ webchat.FileTransfer = widgetFiles{}

func (f widgetFiles) Upload(w http.ResponseWriter, r *http.Request, s webchat.UploadScope) (webchat.File, error) {
	if !f.attachments.Enabled() {
		return webchat.File{}, attachments.ToHTTP(attachments.ErrStorageUnavailable)
	}
	part, err := attachments.FilePart(w, r, f.attachments.MaxBytes())
	if err != nil {
		return webchat.File{}, attachments.ToHTTP(err)
	}
	defer func() { _ = part.Close() }()
	accept := make([]attachments.Kind, len(s.Accept))
	for i, k := range s.Accept {
		accept[i] = attachments.Kind(k)
	}
	visitor := s.VisitorID
	a, err := f.attachments.Upload(r.Context(), attachments.UploadInput{
		TenantID: s.TenantID, ByType: attachments.ByVisitor, ByID: visitor, VisitorID: &visitor, Accept: accept,
		Filename: part.FileName(), Body: part,
	})
	if err != nil {
		return webchat.File{}, attachments.ToHTTP(err)
	}
	return webchat.File{
		ID: a.ID, Kind: string(a.Kind), Filename: a.Filename, ContentType: a.ContentType, Size: a.SizeBytes, Status: string(a.Status),
	}, nil
}

func (f widgetFiles) Serve(w http.ResponseWriter, r *http.Request, s webchat.ReadScope, id uuid.UUID) error {
	c, err := f.attachments.Open(r.Context(), s.TenantID, id, r.Header.Get("Range"), func(ctx context.Context, a attachments.Attachment) error {
		err := s.Check(ctx, webchat.FileRef{MessageID: a.MessageID, VisitorID: a.VisitorID})
		if errors.Is(err, webchat.ErrNotFound) {
			return attachments.ErrNotFound
		}
		return err
	})
	if err != nil {
		return attachments.ToHTTP(err)
	}
	f.attachments.Serve(w, r, c)
	return nil
}
