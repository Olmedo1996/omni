package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Olmedo1996/omni/internal/modules/flows/app"
	"github.com/Olmedo1996/omni/internal/modules/flows/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Server implements the routes of the contract with the use cases.
type Server struct{ uc *app.Service }

// NewServer builds the server.
func NewServer(uc *app.Service) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// ToHTTP maps the module's errors to problems.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	var pe *domain.PublishError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, 0, len(ve.Fields))
		for _, f := range ve.Fields {
			fields = append(fields, httpx.FieldError{Field: f.Field, Code: f.Code})
		}
		return httpx.Validation(fields...)
	case errors.As(err, &pe):
		e := httpx.NewError(http.StatusUnprocessableEntity, "flow_not_publishable", "Some blocks need attention before publishing.")
		for _, p := range pe.Problems {
			field := "graph"
			switch {
			case p.NodeID != "" && p.Handle != "":
				field = "nodes." + p.NodeID + "." + p.Handle
			case p.NodeID != "":
				field = "nodes." + p.NodeID
			}
			e.Fields = append(e.Fields, httpx.FieldError{Field: field, Code: p.Code})
		}
		return e
	case errors.Is(err, domain.ErrNotFound):
		return httpx.NotFound()
	case errors.Is(err, domain.ErrVersionConflict):
		return httpx.NewError(http.StatusConflict, "version_conflict", "The flow changed since you read it.")
	case errors.Is(err, domain.ErrArchived):
		return httpx.NewError(http.StatusConflict, "flow_archived", "Restore the flow to change it.")
	case errors.Is(err, domain.ErrHasRuns):
		return httpx.NewError(http.StatusConflict, "flow_has_runs", "The flow ran in conversations: archive it instead.")
	}
	return httpx.ServiceUnavailable(err)
}

func status(f domain.Flow) FlowStatus {
	switch {
	case f.Archived():
		return Archived
	case f.Published():
		return Published
	}
	return Draft
}

// convert moves a value between the contract's models and the domain through its JSON,
// which both spell the same.
func convert[T any](v any) (T, error) {
	var out T
	raw, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, &domain.ValidationError{Fields: []domain.FieldError{{Field: "graph", Code: "invalid"}}}
	}
	return out, nil
}

func problemsOut(ps []domain.Problem) []FlowProblem {
	out := make([]FlowProblem, 0, len(ps))
	for _, p := range ps {
		fp := FlowProblem{Code: p.Code}
		if p.NodeID != "" {
			n := p.NodeID
			fp.NodeId = &n
		}
		if p.Handle != "" {
			h := p.Handle
			fp.Handle = &h
		}
		out = append(out, fp)
	}
	return out
}

func flowOut(v app.FlowView) (Flow, error) {
	g, err := convert[FlowGraph](v.Draft)
	if err != nil {
		return Flow{}, err
	}
	if g.Nodes == nil {
		g.Nodes = []FlowNode{}
	}
	if g.Edges == nil {
		g.Edges = []FlowEdge{}
	}
	return Flow{Id: v.ID, Name: v.Name, Description: v.Description, Status: status(v.Flow), PublishedVersion: v.PublishedNumber,
		Version: v.Version, Graph: g, Problems: problemsOut(v.Problems), Warnings: problemsOut(v.Warnings),
		CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt}, nil
}

func graphIn(g *FlowGraph) (*domain.Graph, error) {
	if g == nil {
		return nil, nil
	}
	out, err := convert[domain.Graph](g)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ListFlows implements GET /api/v1/flows.
func (s *Server) ListFlows(ctx context.Context, req ListFlowsRequestObject) (ListFlowsResponseObject, error) {
	archived := req.Params.Archived != nil && *req.Params.Archived
	fs, err := s.uc.List(ctx, archived)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := FlowList{Items: make([]FlowSummary, 0, len(fs))}
	for _, f := range fs {
		out.Items = append(out.Items, FlowSummary{Id: f.ID, Name: f.Name, Description: f.Description, Status: status(f),
			PublishedVersion: f.PublishedNumber, ActiveRuns: f.ActiveRuns, Version: f.Version, UpdatedAt: f.UpdatedAt})
	}
	return ListFlows200JSONResponse(out), nil
}

// CreateFlow implements POST /api/v1/flows.
func (s *Server) CreateFlow(ctx context.Context, req CreateFlowRequestObject) (CreateFlowResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("The body is required.")
	}
	g, err := graphIn(req.Body.Graph)
	if err != nil {
		return nil, ToHTTP(err)
	}
	desc := ""
	if req.Body.Description != nil {
		desc = *req.Body.Description
	}
	v, err := s.uc.Create(ctx, app.CreateInput{Name: req.Body.Name, Description: desc, Graph: g})
	if err != nil {
		return nil, ToHTTP(err)
	}
	out, err := flowOut(v)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateFlow201JSONResponse(out), nil
}

// GetFlow implements GET /api/v1/flows/{id}.
func (s *Server) GetFlow(ctx context.Context, req GetFlowRequestObject) (GetFlowResponseObject, error) {
	v, err := s.uc.Get(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out, err := flowOut(v)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetFlow200JSONResponse(out), nil
}

// UpdateFlow implements PATCH /api/v1/flows/{id}.
func (s *Server) UpdateFlow(ctx context.Context, req UpdateFlowRequestObject) (UpdateFlowResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("The body is required.")
	}
	g, err := graphIn(req.Body.Graph)
	if err != nil {
		return nil, ToHTTP(err)
	}
	v, err := s.uc.Update(ctx, req.Id, req.Body.Version, app.UpdateInput{Name: req.Body.Name, Description: req.Body.Description, Graph: g})
	if err != nil {
		return nil, ToHTTP(err)
	}
	out, err := flowOut(v)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateFlow200JSONResponse(out), nil
}

// DeleteFlow implements DELETE /api/v1/flows/{id}.
func (s *Server) DeleteFlow(ctx context.Context, req DeleteFlowRequestObject) (DeleteFlowResponseObject, error) {
	if err := s.uc.Delete(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteFlow204Response{}, nil
}

// PublishFlow implements POST /api/v1/flows/{id}/publish.
func (s *Server) PublishFlow(ctx context.Context, req PublishFlowRequestObject) (PublishFlowResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("The body is required.")
	}
	v, ver, err := s.uc.Publish(ctx, req.Id, req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out, err := flowOut(v)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PublishFlow200JSONResponse{Flow: out, Number: ver.Number}, nil
}

// ArchiveFlow implements POST /api/v1/flows/{id}/archive.
func (s *Server) ArchiveFlow(ctx context.Context, req ArchiveFlowRequestObject) (ArchiveFlowResponseObject, error) {
	v, err := s.uc.Archive(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out, err := flowOut(v)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ArchiveFlow200JSONResponse(out), nil
}

// RestoreFlow implements POST /api/v1/flows/{id}/restore.
func (s *Server) RestoreFlow(ctx context.Context, req RestoreFlowRequestObject) (RestoreFlowResponseObject, error) {
	v, err := s.uc.Restore(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out, err := flowOut(v)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RestoreFlow200JSONResponse(out), nil
}

// TestFlow implements POST /api/v1/flows/test.
func (s *Server) TestFlow(ctx context.Context, req TestFlowRequestObject) (TestFlowResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("The body is required.")
	}
	g, err := graphIn(&req.Body.Graph)
	if err != nil {
		return nil, ToHTTP(err)
	}
	in := app.TestInput{Graph: *g, Condition: req.Body.Condition, Input: domain.Input{Kind: string(req.Body.Input.Kind)}}
	if t := req.Body.Input.Text; t != nil {
		in.Input.Text = *t
	}
	if o := req.Body.Input.Option; o != nil {
		in.Input.ChosenKey = strconv.Itoa(*o)
	}
	if r := req.Body.Run; r != nil {
		in.Run = runIn(*r)
	}
	out, err := s.uc.Test(ctx, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	res := FlowTestResponse{Run: runOut(out.Run), Visited: out.Visited, Messages: make([]FlowTestMessage, 0, len(out.Messages)),
		Effects: make([]FlowTestEffect, 0, len(out.Effects)), AskCondition: out.AskCondition}
	if res.Visited == nil {
		res.Visited = []string{}
	}
	for _, m := range out.Messages {
		tm := FlowTestMessage{Text: m.Text}
		if len(m.Options) > 0 {
			opts := make([]FlowOption, 0, len(m.Options))
			for _, o := range m.Options {
				fo := FlowOption{Id: o.ID, Title: o.Title}
				if o.Description != "" {
					d := o.Description
					fo.Description = &d
				}
				opts = append(opts, fo)
			}
			tm.Options = &opts
		}
		if m.ListButton != "" {
			lb := m.ListButton
			tm.ListButton = &lb
		}
		res.Messages = append(res.Messages, tm)
	}
	for _, e := range out.Effects {
		fe := FlowTestEffect{Kind: FlowTestEffectKind(e.Kind), TeamId: e.TeamID}
		if e.Detail != "" {
			d := e.Detail
			fe.Detail = &d
		}
		if len(e.Actions) > 0 {
			acts, err := convert[[]FlowAction](e.Actions)
			if err != nil {
				return nil, ToHTTP(err)
			}
			fe.Actions = &acts
		}
		res.Effects = append(res.Effects, fe)
	}
	return TestFlow200JSONResponse(res), nil
}

func runIn(r FlowTestRun) domain.Run {
	out := domain.Run{WaitUntil: r.WaitUntil, Answers: map[string]string{}}
	if r.NodeId != nil {
		out.NodeID = *r.NodeId
	}
	if r.Waiting != nil {
		out.Waiting = *r.Waiting
	}
	if r.Retries != nil {
		out.Retries = *r.Retries
	}
	if r.Steps != nil {
		out.Steps = *r.Steps
	}
	if r.Answers != nil {
		for k, v := range *r.Answers {
			out.Answers[k] = v
		}
	}
	return out
}

func runOut(r domain.Run) FlowTestRun {
	node, waiting, retries, steps := r.NodeID, r.Waiting, r.Retries, r.Steps
	answers := r.Answers
	if answers == nil {
		answers = map[string]string{}
	}
	state := FlowTestRunState(r.State)
	out := FlowTestRun{NodeId: &node, Waiting: &waiting, WaitUntil: r.WaitUntil, Retries: &retries, Steps: &steps, Answers: &answers, State: &state}
	if r.Reason != "" {
		reason := r.Reason
		out.Reason = &reason
	}
	return out
}
