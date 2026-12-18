package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/attachments/app"
	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// PolicyUpload is the rate limit policy of uploads, per person (spec 0029 §7).
const PolicyUpload = "attachments.upload"

// UploadLimit is how many uploads one person may make.
var UploadLimit = struct {
	Rate   int
	Period time.Duration
}{Rate: 60, Period: time.Minute}

// TransferTimeout is how long an upload or a download may take: the server's usual 15
// seconds are too short for a 25 MB file on a slow link.
const TransferTimeout = 5 * time.Minute

// extendDeadlines gives the request time to move a file. A writer that cannot change them
// (tests) keeps the server's.
func extendDeadlines(w http.ResponseWriter, read bool) {
	rc := http.NewResponseController(w)
	until := time.Now().Add(TransferTimeout)
	if read {
		_ = rc.SetReadDeadline(until)
	}
	_ = rc.SetWriteDeadline(until)
}

// multipartSlack is what a multipart body may carry beyond the file: boundaries and headers.
const multipartSlack = 64 << 10

// UseCases are what the handler needs of the module (*app.Service).
type UseCases interface {
	Enabled() bool
	MaxBytes() int64
	Upload(ctx context.Context, in app.UploadInput) (domain.Attachment, error)
	Open(ctx context.Context, tenant, id uuid.UUID, rng string, check func(ctx context.Context, a domain.Attachment) error) (app.Content, error)
}

// Conversations checks the access of the signed-in agent. Both return an *httpx.Error as is
// (no session, no company, no permission) and domain.ErrNotFound for a conversation they
// may not see.
type Conversations interface {
	// Reader is the company of a person who may read conversations.
	Reader(ctx context.Context) (tenant uuid.UUID, err error)
	// Access confirms they may read (or write in) the conversation and returns who they are.
	Access(ctx context.Context, conversation uuid.UUID, write bool) (tenant, user uuid.UUID, err error)
}

// Limiter spends one event of a policy for a value.
type Limiter interface {
	Allow(ctx context.Context, policy, value string) (allowed bool, retryAfter time.Duration)
}

// Server implements the generated ServerInterface for the attachments tag.
type Server struct {
	UC            UseCases
	Conversations Conversations
	Limiter       Limiter
	// MapTilesURL is the tile template of the dashboard map ("" = no map).
	MapTilesURL string
	Logger      *slog.Logger
}

var _ ServerInterface = (*Server)(nil)

// Mount registers the routes on r.
func (s *Server) Mount(r chi.Router) {
	HandlerWithOptions(s, ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
}

// GetAttachmentSettings implements GET /api/v1/attachments/settings.
func (s *Server) GetAttachmentSettings(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Conversations.Reader(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, AttachmentSettings{Enabled: s.UC.Enabled(), MaxBytes: s.UC.MaxBytes(), MapTilesUrl: s.MapTilesURL})
}

// UploadConversationFile implements POST /api/v1/conversations/{id}/uploads.
func (s *Server) UploadConversationFile(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	ctx := r.Context()
	tenant, user, err := s.Conversations.Access(ctx, id, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if s.Limiter != nil {
		if ok, retry := s.Limiter.Allow(ctx, PolicyUpload, user.String()); !ok {
			s.fail(w, r, httpx.RateLimited(retry))
			return
		}
	}
	if !s.UC.Enabled() {
		s.fail(w, r, domain.ErrStorageUnavailable)
		return
	}
	part, err := FilePart(w, r, s.UC.MaxBytes())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer func() { _ = part.Close() }()
	conv := id
	a, err := s.UC.Upload(ctx, app.UploadInput{
		TenantID: tenant, ByType: domain.ByUser, ByID: user, ConversationID: &conv,
		Filename: part.FileName(), Body: part,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, Uploaded(a))
}

// Uploaded is the answer to an upload.
func Uploaded(a domain.Attachment) UploadedAttachment {
	return UploadedAttachment{Id: a.ID, Kind: AttachmentKind(a.Kind), Filename: a.Filename, ContentType: a.ContentType, Size: a.SizeBytes}
}

// GetAttachmentContent implements GET /api/v1/attachments/{id}/content.
func (s *Server) GetAttachmentContent(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ GetAttachmentContentParams) {
	ctx := r.Context()
	tenant, err := s.Conversations.Reader(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	c, err := s.UC.Open(ctx, tenant, id, r.Header.Get("Range"), func(ctx context.Context, a domain.Attachment) error {
		if a.ConversationID == nil {
			return domain.ErrNotFound // a visitor's upload before any conversation
		}
		_, _, err := s.Conversations.Access(ctx, *a.ConversationID, false)
		return err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ServeContent(w, r, c, s.Logger)
}

// FilePart reads a multipart/form-data body up to its part named file, which it returns.
// The body is limited to max bytes plus the multipart overhead; the file itself is checked
// by the upload.
func FilePart(w http.ResponseWriter, r *http.Request, maxBytes int64) (*multipart.Part, error) {
	mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" || params["boundary"] == "" {
		return nil, httpx.BadRequest("Send the file as multipart/form-data in a part named file.")
	}
	extendDeadlines(w, true)
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+multipartSlack)
	mr := multipart.NewReader(r.Body, params["boundary"])
	for {
		p, err := mr.NextPart()
		var mbe *http.MaxBytesError
		switch {
		case errors.As(err, &mbe):
			return nil, &domain.TooLargeError{MaxBytes: maxBytes}
		case err != nil:
			return nil, httpx.BadRequest("Send the file as multipart/form-data in a part named file.")
		case p.FormName() == "file":
			return p, nil
		}
		_ = p.Close()
	}
}

// ServeContent answers a download (spec 0029 §5.9): a redirect to a presigned link, or the file
// with headers that keep the browser from running it.
func ServeContent(w http.ResponseWriter, r *http.Request, c app.Content, logger *slog.Logger) {
	h := w.Header()
	h.Set("Cache-Control", "private, no-store")
	if c.URL != "" {
		http.Redirect(w, r, c.URL, http.StatusFound)
		return
	}
	o := c.Object
	defer func() { _ = o.Body.Close() }()
	extendDeadlines(w, false)
	h.Set("Content-Type", c.Attachment.ContentType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("Content-Disposition", c.Disposition)
	h.Set("Accept-Ranges", "bytes")
	status := http.StatusOK
	if o.ContentRange != "" {
		h.Set("Content-Range", o.ContentRange)
		status = http.StatusPartialContent
	}
	if o.Length > 0 {
		h.Set("Content-Length", strconv.FormatInt(o.Length, 10))
	}
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := io.Copy(w, o.Body); err != nil && logger != nil {
		logger.DebugContext(r.Context(), "attachment download cut short",
			slog.String("attachment_id", c.Attachment.ID.String()), slog.Any("error", err))
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.WriteError(w, r, s.Logger, ToHTTP(err))
}

// Error codes of the module (spec 0029 §7). The dashboard and the widget translate them.
const (
	CodeTooLarge          = "attachment_too_large"
	CodeTypeNotAllowed    = "attachment_type_not_allowed"
	CodeKindNotAccepted   = "attachment_kind_not_accepted"
	CodeStorage           = "storage_unavailable"
	CodeNotReady          = "attachment_not_ready"
	CodeEmpty             = "invalid_attachment"
	CodeNotAvailable      = "attachment_not_available"
	CodeAttachmentsOff    = "attachments_disabled"
	detailStorage         = "File storage is not available. Try again later."
	detailTypeNotAllowed  = "This type of file is not allowed."
	detailKindNotAccepted = "This inbox does not accept this kind of file."
)

// ToHTTP turns the errors of the module into problems. An *httpx.Error passes as it is.
func ToHTTP(err error) error {
	var he *httpx.Error
	if errors.As(err, &he) {
		return he
	}
	var tl *domain.TooLargeError
	switch {
	case errors.As(err, &tl):
		e := httpx.NewError(http.StatusRequestEntityTooLarge, CodeTooLarge, "The file is larger than the limit.")
		e.Meta = map[string]string{"max_bytes": strconv.FormatInt(tl.MaxBytes, 10)}
		return e
	case errors.Is(err, domain.ErrNotFound):
		return httpx.NotFound()
	case errors.Is(err, domain.ErrTypeNotAllowed):
		return httpx.NewError(http.StatusUnsupportedMediaType, CodeTypeNotAllowed, detailTypeNotAllowed)
	case errors.Is(err, domain.ErrKindNotAccepted):
		return httpx.NewError(http.StatusUnsupportedMediaType, CodeKindNotAccepted, detailKindNotAccepted)
	case errors.Is(err, domain.ErrEmpty):
		return httpx.NewError(http.StatusUnprocessableEntity, CodeEmpty, "The file is empty.")
	case errors.Is(err, domain.ErrNotReady):
		return httpx.NewError(http.StatusConflict, CodeNotReady, "The file is not ready.")
	case errors.Is(err, domain.ErrNotAvailable), errors.Is(err, domain.ErrTooMany):
		return httpx.NewError(http.StatusConflict, CodeNotAvailable, "A file is not one of your uploads here, or was already sent. Upload it again.")
	case errors.Is(err, domain.ErrStorageUnavailable):
		e := httpx.NewError(http.StatusServiceUnavailable, CodeStorage, detailStorage)
		e.Err = err
		return e
	}
	return httpx.ServiceUnavailable(err)
}
