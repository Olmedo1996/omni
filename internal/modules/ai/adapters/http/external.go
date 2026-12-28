package http

import (
	"context"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// External actions of the assistant (spec 0064 §4.3).

func toExternal(a domain.ExternalAction) AIExternalAction {
	has := a.HasCredential
	auth := AIExternalAuth{Kind: AIExternalAuthKind(a.AuthKind), HasCredential: &has}
	if a.AuthHeader != "" {
		h := a.AuthHeader
		auth.Header = &h
	}
	headers := make([]AIExternalHeader, len(a.Headers))
	for i, h := range a.Headers {
		headers[i] = AIExternalHeader{Name: h.Name, Value: h.Value}
	}
	params := make([]AIExternalParam, len(a.Params))
	for i, p := range a.Params {
		params[i] = AIExternalParam{Name: p.Name, Type: AIExternalParamType(p.Type), Required: p.Required}
		if p.Description != "" {
			d := p.Description
			params[i].Description = &d
		}
	}
	fields := a.Fields
	if fields == nil {
		fields = []string{}
	}
	return AIExternalAction{
		Id: a.ID, Name: a.Name, Description: a.Description, Method: AIExternalActionMethod(a.Method), Url: a.URL,
		Auth: auth, Headers: headers, Params: params, Identity: AIExternalActionIdentity(a.Identity), Body: a.Body,
		Fields: fields, Enabled: a.Enabled, Version: a.Version, LastCalledAt: a.LastCalledAt, LastStatus: a.LastStatus,
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}
}

func fromExternal(name, description, method, url string, auth AIExternalAuth, headers []AIExternalHeader, params []AIExternalParam, identity, body string, fields []string, enabled bool) domain.ExternalInput {
	in := domain.ExternalInput{
		Name: name, Description: description, Method: method, URL: url, AuthKind: string(auth.Kind),
		Credential: auth.Credential, Identity: identity, Body: body, Fields: fields, Enabled: enabled,
	}
	if auth.Header != nil {
		in.AuthHeader = *auth.Header
	}
	for _, h := range headers {
		in.Headers = append(in.Headers, domain.Header{Name: h.Name, Value: h.Value})
	}
	for _, p := range params {
		dp := domain.Param{Name: p.Name, Type: string(p.Type), Required: p.Required}
		if p.Description != nil {
			dp.Description = *p.Description
		}
		in.Params = append(in.Params, dp)
	}
	return in
}

// ListAIExternalActions implements StrictServerInterface.
func (s *Server) ListAIExternalActions(ctx context.Context, _ ListAIExternalActionsRequestObject) (ListAIExternalActionsResponseObject, error) {
	all, err := s.svc.ListExternal(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	items := make([]AIExternalAction, len(all))
	for i, a := range all {
		items[i] = toExternal(a)
	}
	return ListAIExternalActions200JSONResponse{Items: items}, nil
}

// GetAIExternalAction implements StrictServerInterface.
func (s *Server) GetAIExternalAction(ctx context.Context, req GetAIExternalActionRequestObject) (GetAIExternalActionResponseObject, error) {
	a, err := s.svc.GetExternal(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetAIExternalAction200JSONResponse(toExternal(a)), nil
}

// CreateAIExternalAction implements StrictServerInterface.
func (s *Server) CreateAIExternalAction(ctx context.Context, req CreateAIExternalActionRequestObject) (CreateAIExternalActionResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	b := req.Body
	a, secret, err := s.svc.CreateExternal(ctx, fromExternal(b.Name, b.Description, string(b.Method), b.Url, b.Auth, b.Headers, b.Params, string(b.Identity), b.Body, b.Fields, b.Enabled))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateAIExternalAction201JSONResponse{Action: toExternal(a), SigningSecret: secret}, nil
}

// UpdateAIExternalAction implements StrictServerInterface.
func (s *Server) UpdateAIExternalAction(ctx context.Context, req UpdateAIExternalActionRequestObject) (UpdateAIExternalActionResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	b := req.Body
	a, err := s.svc.UpdateExternal(ctx, req.Id, b.Version, fromExternal(b.Name, b.Description, string(b.Method), b.Url, b.Auth, b.Headers, b.Params, string(b.Identity), b.Body, b.Fields, b.Enabled))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateAIExternalAction200JSONResponse(toExternal(a)), nil
}

// DeleteAIExternalAction implements StrictServerInterface.
func (s *Server) DeleteAIExternalAction(ctx context.Context, req DeleteAIExternalActionRequestObject) (DeleteAIExternalActionResponseObject, error) {
	if err := s.svc.DeleteExternal(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteAIExternalAction204Response{}, nil
}

// RotateAIExternalActionSecret implements StrictServerInterface.
func (s *Server) RotateAIExternalActionSecret(ctx context.Context, req RotateAIExternalActionSecretRequestObject) (RotateAIExternalActionSecretResponseObject, error) {
	a, secret, err := s.svc.RotateExternalSecret(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RotateAIExternalActionSecret200JSONResponse{Action: toExternal(a), SigningSecret: secret}, nil
}

// TestAIExternalAction implements StrictServerInterface.
func (s *Server) TestAIExternalAction(ctx context.Context, req TestAIExternalActionRequestObject) (TestAIExternalActionResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	var ident domain.Identity
	if req.Body.Phone != nil {
		ident.Phone = *req.Body.Phone
	}
	if req.Body.Identifier != nil {
		ident.Identifier = *req.Body.Identifier
	}
	r, err := s.svc.TestExternal(ctx, req.Id, req.Body.Input, ident)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := AIExternalActionTestResult{Ok: r.OK, Status: r.Status, DurationMs: int(r.Duration.Milliseconds()), Result: r.Result, Body: r.Body}
	if r.Problem != nil {
		out.Problem = &struct {
			Code  AIExternalActionTestResultProblemCode `json:"code"`
			Field string                                `json:"field"`
		}{Code: AIExternalActionTestResultProblemCode(r.Problem.Code), Field: r.Problem.Field}
	}
	return TestAIExternalAction200JSONResponse(out), nil
}
