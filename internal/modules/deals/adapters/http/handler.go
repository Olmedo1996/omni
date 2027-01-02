package http

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Olmedo1996/omni/internal/modules/deals/app"
	"github.com/Olmedo1996/omni/internal/modules/deals/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Server implements the routes of the contract with the use cases.
type Server struct{ uc *app.Service }

// NewServer builds the server.
func NewServer(uc *app.Service) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

var errCursor = errors.New("deals: invalid cursor")

// ToHTTP maps the module's errors to problems.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, 0, len(ve.Fields))
		for _, f := range ve.Fields {
			fields = append(fields, httpx.FieldError{Field: f.Field, Code: f.Code})
		}
		return httpx.Validation(fields...)
	case errors.Is(err, domain.ErrNotFound):
		return httpx.NotFound()
	case errors.Is(err, domain.ErrVersionConflict):
		return httpx.NewError(http.StatusConflict, "version_conflict", "It changed since you read it.")
	case errors.Is(err, domain.ErrStageNotEmpty):
		return httpx.NewError(http.StatusConflict, "stage_not_empty", "Move the deals of the stage before archiving it or changing its kind.")
	case errors.Is(err, domain.ErrArchived):
		return httpx.NewError(http.StatusConflict, "pipeline_archived", "The pipeline is archived.")
	case errors.Is(err, errCursor):
		return httpx.NewError(http.StatusUnprocessableEntity, "invalid_cursor", "The cursor is not of this list.")
	}
	return httpx.ServiceUnavailable(err)
}

func stageOut(s domain.Stage) Stage {
	return Stage{Id: s.ID, Name: s.Name, Kind: StageKind(s.Kind), Probability: s.Probability, Position: s.Position}
}

func pipelineOut(p domain.Pipeline) Pipeline {
	stages := make([]Stage, 0, len(p.Stages))
	for _, s := range p.Stages {
		stages = append(stages, stageOut(s))
	}
	return Pipeline{Id: p.ID, Name: p.Name, Currency: p.Currency, IsDefault: p.IsDefault, Archived: p.Archived, Version: p.Version, Stages: stages}
}

func dateOut(t *time.Time) *openapi_types.Date {
	if t == nil {
		return nil
	}
	return &openapi_types.Date{Time: *t}
}

func dateIn(d *openapi_types.Date) *time.Time {
	if d == nil {
		return nil
	}
	t := d.Time
	return &t
}

func dealOut(d domain.Deal) Deal {
	return Deal{Id: d.ID, PipelineId: d.PipelineID, StageId: d.StageID, Title: d.Title, ContactId: d.ContactID, ContactName: d.ContactName,
		ConversationId: d.ConversationID, OwnerId: d.OwnerID, OwnerName: d.OwnerName, AmountCents: d.AmountCents,
		ExpectedCloseOn: dateOut(d.ExpectedCloseOn), Notes: d.Notes, Status: StageKind(d.Status), LostReason: d.LostReason,
		ClosedAt: d.ClosedAt, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}
}

func dealsOut(list []domain.Deal) []Deal {
	out := make([]Deal, 0, len(list))
	for _, d := range list {
		out = append(out, dealOut(d))
	}
	return out
}

func stagesIn(list []StageInput) []domain.StageDraft {
	out := make([]domain.StageDraft, 0, len(list))
	for _, s := range list {
		d := domain.StageDraft{ID: s.Id, Name: s.Name, Kind: domain.Kind(s.Kind)}
		if s.Probability != nil {
			d.Probability = *s.Probability
		}
		out = append(out, d)
	}
	return out
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func boardQuery(mine *bool, q *string) app.BoardQuery {
	return app.BoardQuery{Mine: deref(mine), Q: deref(q)}
}

type cursorWire struct {
	P float64   `json:"p"`
	I uuid.UUID `json:"i"`
}

func encodeCursor(c *app.Cursor) *string {
	if c == nil {
		return nil
	}
	b, _ := json.Marshal(cursorWire{P: c.Position, I: c.ID})
	s := base64.RawURLEncoding.EncodeToString(b)
	return &s
}

func decodeCursor(s *string) (*app.Cursor, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(*s)
	if err != nil {
		return nil, errCursor
	}
	var w cursorWire
	if err := json.Unmarshal(b, &w); err != nil {
		return nil, errCursor
	}
	return &app.Cursor{Position: w.P, ID: w.I}, nil
}

// ListPipelines implements StrictServerInterface.
func (s *Server) ListPipelines(ctx context.Context, r ListPipelinesRequestObject) (ListPipelinesResponseObject, error) {
	list, err := s.uc.Pipelines(ctx, deref(r.Params.Archived))
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := make([]Pipeline, 0, len(list))
	for _, p := range list {
		out = append(out, pipelineOut(p))
	}
	return ListPipelines200JSONResponse(PipelineList{Items: out}), nil
}

// CreatePipeline implements StrictServerInterface.
func (s *Server) CreatePipeline(ctx context.Context, r CreatePipelineRequestObject) (CreatePipelineResponseObject, error) {
	in := app.PipelineInput{Name: r.Body.Name, Currency: r.Body.Currency}
	if r.Body.Stages != nil {
		for _, st := range *r.Body.Stages {
			in.Stages = append(in.Stages, domain.StageDraft{Name: st.Name, Kind: domain.Kind(st.Kind), Probability: deref(st.Probability)})
		}
	}
	p, err := s.uc.CreatePipeline(ctx, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreatePipeline201JSONResponse(pipelineOut(p)), nil
}

// GetPipeline implements StrictServerInterface.
func (s *Server) GetPipeline(ctx context.Context, r GetPipelineRequestObject) (GetPipelineResponseObject, error) {
	p, err := s.uc.Pipeline(ctx, r.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetPipeline200JSONResponse(pipelineOut(p)), nil
}

// UpdatePipeline implements StrictServerInterface.
func (s *Server) UpdatePipeline(ctx context.Context, r UpdatePipelineRequestObject) (UpdatePipelineResponseObject, error) {
	p, err := s.uc.UpdatePipeline(ctx, r.Id, app.PipelinePatch{Name: r.Body.Name, Currency: r.Body.Currency, Archived: r.Body.Archived, Version: r.Body.Version})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdatePipeline200JSONResponse(pipelineOut(p)), nil
}

// SetPipelineStages implements StrictServerInterface.
func (s *Server) SetPipelineStages(ctx context.Context, r SetPipelineStagesRequestObject) (SetPipelineStagesResponseObject, error) {
	p, err := s.uc.SetStages(ctx, r.Id, r.Body.Version, stagesIn(r.Body.Stages))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetPipelineStages200JSONResponse(pipelineOut(p)), nil
}

// GetPipelineBoard implements StrictServerInterface.
func (s *Server) GetPipelineBoard(ctx context.Context, r GetPipelineBoardRequestObject) (GetPipelineBoardResponseObject, error) {
	b, err := s.uc.Board(ctx, r.Id, boardQuery(r.Params.Mine, r.Params.Q))
	if err != nil {
		return nil, ToHTTP(err)
	}
	cols := make([]BoardColumn, 0, len(b.Columns))
	for _, c := range b.Columns {
		cols = append(cols, BoardColumn{Stage: stageOut(c.Stage), Count: c.Count, AmountCents: c.Amount, WeightedCents: c.Weighted,
			Deals: dealsOut(c.Deals), More: c.More})
	}
	return GetPipelineBoard200JSONResponse(Board{Pipeline: pipelineOut(b.Pipeline), Columns: cols}), nil
}

// GetPipelineReport implements StrictServerInterface.
func (s *Server) GetPipelineReport(ctx context.Context, r GetPipelineReportRequestObject) (GetPipelineReportResponseObject, error) {
	days := 30
	if r.Params.Days != nil {
		days = int(*r.Params.Days)
	}
	rep, err := s.uc.Report(ctx, r.Id, days)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := PipelineReport{
		PipelineId: rep.Pipeline.ID, Currency: rep.Pipeline.Currency, Days: rep.Days, Created: rep.Created,
		Won: rep.Won, WonAmountCents: rep.WonAmount, Lost: rep.Lost, LostAmountCents: rep.LostAmount,
		WonDays: float32(rep.WonDays), WinRate: rep.WinRate(),
		Stages: []ReportStage{}, LostReasons: []ReportLostReason{}, Owners: []ReportOwner{},
	}
	for _, st := range rep.Stages {
		out.Stages = append(out.Stages, ReportStage{StageId: st.Stage.ID, Name: st.Stage.Name, Reached: st.Reached,
			OpenCount: st.OpenCount, OpenAmountCents: st.OpenAmount})
	}
	for _, l := range rep.LostReasons {
		out.LostReasons = append(out.LostReasons, ReportLostReason{Reason: l.Reason, Count: l.Count})
	}
	for _, o := range rep.Owners {
		out.Owners = append(out.Owners, ReportOwner{OwnerId: o.OwnerID, Won: o.Won, WonAmountCents: o.WonAmount,
			Open: o.Open, OpenAmountCents: o.OpenAmount})
	}
	return GetPipelineReport200JSONResponse(out), nil
}

// ListStageDeals implements StrictServerInterface.
func (s *Server) ListStageDeals(ctx context.Context, r ListStageDealsRequestObject) (ListStageDealsResponseObject, error) {
	after, err := decodeCursor(r.Params.Cursor)
	if err != nil {
		return nil, ToHTTP(err)
	}
	list, next, err := s.uc.StageDeals(ctx, r.Stage, boardQuery(r.Params.Mine, r.Params.Q), after, deref(r.Params.Limit))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ListStageDeals200JSONResponse(DealPage{Items: dealsOut(list), NextCursor: encodeCursor(next)}), nil
}

// CreateDeal implements StrictServerInterface.
func (s *Server) CreateDeal(ctx context.Context, r CreateDealRequestObject) (CreateDealResponseObject, error) {
	b := r.Body
	in := app.DealInput{DealFields: domain.DealFields{Title: b.Title, AmountCents: deref(b.AmountCents), ExpectedCloseOn: dateIn(b.ExpectedCloseOn),
		Notes: deref(b.Notes), OwnerID: b.OwnerId}, PipelineID: b.PipelineId, StageID: b.StageId, ContactID: b.ContactId,
		ConversationID: b.ConversationId, OwnerSet: b.OwnerId != nil}
	d, err := s.uc.CreateDeal(ctx, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateDeal201JSONResponse(dealOut(d)), nil
}

// GetDeal implements StrictServerInterface.
func (s *Server) GetDeal(ctx context.Context, r GetDealRequestObject) (GetDealResponseObject, error) {
	d, err := s.uc.Deal(ctx, r.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetDeal200JSONResponse(dealOut(d)), nil
}

// UpdateDeal implements StrictServerInterface.
func (s *Server) UpdateDeal(ctx context.Context, r UpdateDealRequestObject) (UpdateDealResponseObject, error) {
	b := r.Body
	d, err := s.uc.UpdateDeal(ctx, r.Id, domain.DealFields{Title: b.Title, AmountCents: b.AmountCents, ExpectedCloseOn: dateIn(b.ExpectedCloseOn),
		Notes: b.Notes, OwnerID: b.OwnerId}, b.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateDeal200JSONResponse(dealOut(d)), nil
}

// DeleteDeal implements StrictServerInterface.
func (s *Server) DeleteDeal(ctx context.Context, r DeleteDealRequestObject) (DeleteDealResponseObject, error) {
	if err := s.uc.DeleteDeal(ctx, r.Id, r.Params.Version); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteDeal204Response{}, nil
}

// MoveDeal implements StrictServerInterface.
func (s *Server) MoveDeal(ctx context.Context, r MoveDealRequestObject) (MoveDealResponseObject, error) {
	b := r.Body
	d, err := s.uc.MoveDeal(ctx, r.Id, app.MoveInput{StageID: b.StageId, BeforeID: b.BeforeId, AfterID: b.AfterId, LostReason: b.LostReason, Version: b.Version})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return MoveDeal200JSONResponse(dealOut(d)), nil
}

// ListDealEvents implements StrictServerInterface.
func (s *Server) ListDealEvents(ctx context.Context, r ListDealEventsRequestObject) (ListDealEventsResponseObject, error) {
	list, err := s.uc.Events(ctx, r.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := make([]DealEvent, 0, len(list))
	for _, e := range list {
		out = append(out, DealEvent{Id: e.ID, Kind: DealEventKind(e.Kind), FromStage: e.FromStage, ToStage: e.ToStage, ActorId: e.ActorID,
			ActorName: e.ActorName, At: e.At})
	}
	return ListDealEvents200JSONResponse(DealEventList{Items: out}), nil
}

// ListContactDeals implements StrictServerInterface.
func (s *Server) ListContactDeals(ctx context.Context, r ListContactDealsRequestObject) (ListContactDealsResponseObject, error) {
	list, err := s.uc.ContactDeals(ctx, r.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ListContactDeals200JSONResponse(DealList{Items: dealsOut(list)}), nil
}

// ListConversationDeals implements StrictServerInterface.
func (s *Server) ListConversationDeals(ctx context.Context, r ListConversationDealsRequestObject) (ListConversationDealsResponseObject, error) {
	list, err := s.uc.ConversationDeals(ctx, r.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ListConversationDeals200JSONResponse(DealList{Items: dealsOut(list)}), nil
}
