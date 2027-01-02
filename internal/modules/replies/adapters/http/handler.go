package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/replies/app"
	"github.com/Olmedo1996/omni/internal/modules/replies/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body: ten actions of up to 4096 characters each.
const MaxBodyBytes = 64 << 10

// UseCases are the use cases as the handler needs them (*app.Service). Each one checks its
// own permission: the handler does not.
type UseCases interface {
	ListReplies(ctx context.Context, f app.ListFilter) ([]domain.Reply, error)
	CreateReply(ctx context.Context, scope domain.Scope, shortcut, title, body string, options *domain.Options) (domain.Reply, error)
	UpdateReply(ctx context.Context, id uuid.UUID, version int32, shortcut, title, body string, options *domain.Options) (domain.Reply, error)
	DeleteReply(ctx context.Context, id uuid.UUID) error
	ListMacros(ctx context.Context) ([]domain.Macro, error)
	GetMacro(ctx context.Context, id uuid.UUID) (domain.Macro, error)
	CreateMacro(ctx context.Context, scope domain.Scope, name string, actions []domain.Action) (domain.Macro, error)
	UpdateMacro(ctx context.Context, id uuid.UUID, version int32, name string, actions []domain.Action) (domain.Macro, error)
	DeleteMacro(ctx context.Context, id uuid.UUID) error
	PreviewMacro(ctx context.Context, conversation, macro uuid.UUID) (app.Preview, error)
	ApplyMacro(ctx context.Context, conversation, macro uuid.UUID, version int32, key string) (app.ApplyResult, error)
	Signature(ctx context.Context) (domain.Signature, error)
	SaveSignature(ctx context.Context, body string, on domain.SignDefault) (domain.Signature, error)
}

// Server implements the generated StrictServerInterface for the replies tag.
type Server struct{ uc UseCases }

// NewServer returns the replies HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors of the use cases (spec 0024 §7). An *httpx.Error
// passes as it is; anything else is a 503.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	var na *domain.NotApplicableError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	case errors.As(err, &na):
		e := httpx.NewError(http.StatusUnprocessableEntity, "macro_not_applicable", "Some actions of the macro cannot be applied to this conversation; nothing was applied.")
		for _, p := range na.Problems {
			e.Fields = append(e.Fields, httpx.FieldError{Field: "actions." + strconv.Itoa(p.Index), Code: p.Reason})
		}
		return e
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrForbidden, http.StatusForbidden, httpx.CodeForbidden, "Only admins and supervisors change the shared replies and macros."},
		{domain.ErrShortcutTaken, http.StatusConflict, "reply_shortcut_taken", "Another reply of the same scope has that shortcut."},
		{domain.ErrNameTaken, http.StatusConflict, "macro_name_taken", "Another macro of the same scope has that name."},
		{domain.ErrVersionConflict, http.StatusConflict, "version_conflict", "Somebody else changed it; reload it."},
		{domain.ErrMacroChanged, http.StatusConflict, "macro_changed", "The macro changed after the preview."},
		{domain.ErrKeyReused, http.StatusConflict, "idempotency_key_reused", "The idempotency key was used for something else."},
		{domain.ErrUnknownVariable, http.StatusUnprocessableEntity, "unknown_variable", "The text uses a variable that does not exist."},
		{domain.ErrInvalidAction, http.StatusUnprocessableEntity, "invalid_action", "An action of the macro is invalid."},
		{domain.ErrLimitReached, http.StatusUnprocessableEntity, "limit_reached", "The limit was reached."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func limitError(err error, code string) error {
	if errors.Is(err, domain.ErrLimitReached) {
		return httpx.NewError(http.StatusUnprocessableEntity, code, "The limit was reached.")
	}
	return ToHTTP(err)
}

func badBody() error { return httpx.BadRequest("A JSON body is required.") }

func toReply(r domain.Reply) CannedReply {
	out := CannedReply{
		Id: r.ID, Scope: Scope(r.Scope()), Shortcut: r.Shortcut, Title: r.Title, Body: r.Body,
		Version: r.Version, UpdatedAt: r.UpdatedAt,
	}
	if o := r.Options; o != nil {
		opts := OptionsToSend{Items: make([]OptionToSend, len(o.Items))}
		if o.ListButton != "" {
			b := o.ListButton
			opts.ListButton = &b
		}
		for i, it := range o.Items {
			opts.Items[i] = OptionToSend{Title: it.Title}
			if it.Description != "" {
				d := it.Description
				opts.Items[i].Description = &d
			}
		}
		out.Options = &opts
	}
	return out
}

// fromOptions reads the options of a reply (spec 0062).
func fromOptions(o *OptionsToSend) *domain.Options {
	if o == nil {
		return nil
	}
	out := &domain.Options{Items: make([]domain.Option, len(o.Items))}
	if o.ListButton != nil {
		out.ListButton = *o.ListButton
	}
	for i, it := range o.Items {
		out.Items[i] = domain.Option{Title: it.Title}
		if it.Description != nil {
			out.Items[i].Description = *it.Description
		}
	}
	return out
}

func toAction(a domain.Action) MacroAction {
	out := MacroAction{Type: MacroActionType(a.Type), TeamId: a.TeamID, UserId: a.UserID}
	if a.Body != "" {
		out.Body = &a.Body
	}
	if len(a.Tags) > 0 {
		tags := a.Tags
		out.Tags = &tags
	}
	if a.Priority != "" {
		p := MacroActionPriority(a.Priority)
		out.Priority = &p
	}
	if a.To != "" {
		to := MacroActionTo(a.To)
		out.To = &to
	}
	return out
}

func fromActions(in []MacroAction) []domain.Action {
	out := make([]domain.Action, len(in))
	for i, a := range in {
		d := domain.Action{Type: domain.ActionType(a.Type), TeamID: a.TeamId, UserID: a.UserId}
		if a.Body != nil {
			d.Body = *a.Body
		}
		if a.Tags != nil {
			d.Tags = *a.Tags
		}
		if a.Priority != nil {
			d.Priority = string(*a.Priority)
		}
		if a.To != nil {
			d.To = domain.AssignTo(*a.To)
		}
		out[i] = d
	}
	return out
}

func toMacro(m domain.Macro) Macro {
	out := Macro{Id: m.ID, Scope: Scope(m.Scope()), Name: m.Name, Version: m.Version, UpdatedAt: m.UpdatedAt}
	out.Actions = make([]MacroAction, len(m.Actions))
	for i, a := range m.Actions {
		out.Actions[i] = toAction(a)
	}
	return out
}

// ListReplies implements GET /api/v1/replies.
func (s *Server) ListReplies(ctx context.Context, req ListRepliesRequestObject) (ListRepliesResponseObject, error) {
	f := app.ListFilter{}
	if req.Params.Q != nil {
		f.Q = *req.Params.Q
	}
	if req.Params.Scope != nil {
		f.Scope = string(*req.Params.Scope)
	}
	rs, err := s.uc.ListReplies(ctx, f)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := CannedReplyList{Items: make([]CannedReply, len(rs))}
	for i, r := range rs {
		out.Items[i] = toReply(r)
	}
	return ListReplies200JSONResponse(out), nil
}

// CreateReply implements POST /api/v1/replies.
func (s *Server) CreateReply(ctx context.Context, req CreateReplyRequestObject) (CreateReplyResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	b := req.Body
	r, err := s.uc.CreateReply(ctx, domain.Scope(b.Scope), b.Shortcut, b.Title, b.Body, fromOptions(b.Options))
	if err != nil {
		return nil, limitError(err, "reply_limit_reached")
	}
	return CreateReply201JSONResponse(toReply(r)), nil
}

// UpdateReply implements PATCH /api/v1/replies/{id}.
func (s *Server) UpdateReply(ctx context.Context, req UpdateReplyRequestObject) (UpdateReplyResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	b := req.Body
	r, err := s.uc.UpdateReply(ctx, req.Id, b.Version, b.Shortcut, b.Title, b.Body, fromOptions(b.Options))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateReply200JSONResponse(toReply(r)), nil
}

// DeleteReply implements DELETE /api/v1/replies/{id}.
func (s *Server) DeleteReply(ctx context.Context, req DeleteReplyRequestObject) (DeleteReplyResponseObject, error) {
	if err := s.uc.DeleteReply(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteReply204Response{}, nil
}

// ListMacros implements GET /api/v1/macros.
func (s *Server) ListMacros(ctx context.Context, _ ListMacrosRequestObject) (ListMacrosResponseObject, error) {
	ms, err := s.uc.ListMacros(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := MacroList{Items: make([]Macro, len(ms))}
	for i, m := range ms {
		out.Items[i] = toMacro(m)
	}
	return ListMacros200JSONResponse(out), nil
}

// GetMacro implements GET /api/v1/macros/{id}.
func (s *Server) GetMacro(ctx context.Context, req GetMacroRequestObject) (GetMacroResponseObject, error) {
	m, err := s.uc.GetMacro(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetMacro200JSONResponse(toMacro(m)), nil
}

// CreateMacro implements POST /api/v1/macros.
func (s *Server) CreateMacro(ctx context.Context, req CreateMacroRequestObject) (CreateMacroResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	m, err := s.uc.CreateMacro(ctx, domain.Scope(req.Body.Scope), req.Body.Name, fromActions(req.Body.Actions))
	if err != nil {
		return nil, limitError(err, "macro_limit_reached")
	}
	return CreateMacro201JSONResponse(toMacro(m)), nil
}

// UpdateMacro implements PATCH /api/v1/macros/{id}.
func (s *Server) UpdateMacro(ctx context.Context, req UpdateMacroRequestObject) (UpdateMacroResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	m, err := s.uc.UpdateMacro(ctx, req.Id, req.Body.Version, req.Body.Name, fromActions(req.Body.Actions))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateMacro200JSONResponse(toMacro(m)), nil
}

// DeleteMacro implements DELETE /api/v1/macros/{id}.
func (s *Server) DeleteMacro(ctx context.Context, req DeleteMacroRequestObject) (DeleteMacroResponseObject, error) {
	if err := s.uc.DeleteMacro(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteMacro204Response{}, nil
}

// PreviewMacro implements POST /api/v1/conversations/{id}/macros/{macro_id}/preview.
func (s *Server) PreviewMacro(ctx context.Context, req PreviewMacroRequestObject) (PreviewMacroResponseObject, error) {
	p, err := s.uc.PreviewMacro(ctx, req.Id, req.MacroId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := MacroPreview{MacroId: p.Macro.ID, MacroVersion: p.Macro.Version, Applicable: p.Applicable,
		Actions: make([]MacroPreviewAction, len(p.Actions))}
	for i, a := range p.Actions {
		pa := MacroPreviewAction{Index: a.Index, Action: toAction(a.Action), MissingVariables: a.Missing}
		if pa.MissingVariables == nil {
			pa.MissingVariables = []string{}
		}
		if a.Problem != "" {
			r := MacroProblemReason(a.Problem)
			pa.Problem = &r
		}
		out.Actions[i] = pa
	}
	return PreviewMacro200JSONResponse(out), nil
}

// ApplyMacro implements POST /api/v1/conversations/{id}/macros/{macro_id}/apply.
func (s *Server) ApplyMacro(ctx context.Context, req ApplyMacroRequestObject) (ApplyMacroResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	r, err := s.uc.ApplyMacro(ctx, req.Id, req.MacroId, req.Body.MacroVersion, req.Body.IdempotencyKey)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := MacroApplication{MacroId: r.MacroID, ConversationId: r.ConversationID, Duplicate: r.Duplicate,
		Results: make([]MacroActionResult, len(r.Results))}
	for i, a := range r.Results {
		out.Results[i] = MacroActionResult{Index: a.Index, Action: MacroActionType(a.Action), Outcome: MacroActionResultOutcome(a.Outcome)}
	}
	return ApplyMacro200JSONResponse(out), nil
}

func toSignature(sig domain.Signature) Signature {
	return Signature{Body: sig.Body, DefaultOn: SignatureDefaultOn(sig.DefaultOn)}
}

// GetMySignature implements GET /api/v1/me/signature (spec 0080).
func (s *Server) GetMySignature(ctx context.Context, _ GetMySignatureRequestObject) (GetMySignatureResponseObject, error) {
	sig, err := s.uc.Signature(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetMySignature200JSONResponse(toSignature(sig)), nil
}

// SetMySignature implements PUT /api/v1/me/signature (spec 0080).
func (s *Server) SetMySignature(ctx context.Context, req SetMySignatureRequestObject) (SetMySignatureResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	sig, err := s.uc.SaveSignature(ctx, req.Body.Body, domain.SignDefault(req.Body.DefaultOn))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetMySignature200JSONResponse(toSignature(sig)), nil
}
