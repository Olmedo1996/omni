package http

import (
	"context"
	"errors"
	"math"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/ai/app"
	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body: a draft of 8 000 characters or a prompt.
const MaxBodyBytes = 64 << 10

// Server implements the generated StrictServerInterface for the ai tag.
type Server struct{ svc *app.Service }

// NewServer returns the AI HTTP server.
func NewServer(svc *app.Service) *Server { return &Server{svc: svc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors of the use cases. An *httpx.Error passes as it is.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	var pe *domain.ProviderError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	case errors.As(err, &pe):
		// 424 and not 502: the caller needs the reason, which a 5xx would hide.
		e := httpx.NewError(http.StatusFailedDependency, "ai_provider_error", "The AI provider did not answer.")
		e.Meta = map[string]string{"reason": pe.Reason}
		return e
	case errors.Is(err, context.Canceled):
		return httpx.NewError(499, "canceled", "")
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrVersion, http.StatusConflict, "version_conflict", "Somebody else changed it; reload it."},
		{domain.ErrNameTaken, http.StatusConflict, "ai_provider_name_taken", "Another provider has that name."},
		{domain.ErrActionNameTaken, http.StatusConflict, "ai_name_taken", "Another external action has that name."},
		{domain.ErrModelTaken, http.StatusConflict, "ai_model_taken", "The provider already has that model."},
		{domain.ErrNotConfigured, http.StatusUnprocessableEntity, "ai_not_configured", "This AI action has no model."},
		{domain.ErrDisabled, http.StatusUnprocessableEntity, "ai_disabled", "The AI is turned off."},
		{domain.ErrBudgetReached, http.StatusPaymentRequired, "ai_budget_reached", "The AI budget of the month was reached."},
		{domain.ErrDailyLimit, http.StatusTooManyRequests, "ai_daily_limit", "The daily AI limit was reached."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

// micros turns USD with 6 decimals into millionths.
func micros(v *float64) int64 {
	if v == nil || *v < 0 || math.IsNaN(*v) || math.IsInf(*v, 0) {
		if v != nil && *v < 0 {
			return -1
		}
		return 0
	}
	if *v > 1e9 {
		return math.MaxInt64 / 2
	}
	return int64(math.Round(*v * 1e6))
}

func usd(e8 int64) float64 { return float64(e8) / 1e8 }

func toProvider(p domain.Provider) AIProvider {
	out := AIProvider{
		Id: p.ID, Kind: AIProviderKind(p.Kind), Name: p.Name, BaseUrl: p.BaseURL, HasKey: p.HasKey, KeyLast4: p.KeyLast4,
		LastErrorAt: p.LastErrorAt, LastOkAt: p.LastOKAt, Version: p.Version, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
	if p.LastError != "" {
		e := p.LastError
		out.LastError = &e
	}
	return out
}

func toModel(m domain.Model, used map[uuid.UUID][]AIFeature) AIModel {
	features := used[m.ID]
	if features == nil {
		features = []AIFeature{}
	}
	return AIModel{
		Id: m.ID, ProviderId: m.ProviderID, Model: m.Model, Purpose: AIModelPurpose(m.Purpose),
		InputPricePerMtok: float64(m.InputPriceMicros) / 1e6, OutputPricePerMtok: float64(m.OutputPriceMicros) / 1e6,
		PricePerMinute: float64(m.MinutePriceMicros) / 1e6, Vision: m.Vision, Features: features, Version: m.Version,
	}
}

func toTest(r app.TestResult) AITestResult {
	out := AITestResult{Ok: r.OK}
	if r.Reason != "" {
		reason := r.Reason
		out.Reason = &reason
	}
	if r.Models != nil {
		models := r.Models
		out.Models = &models
	}
	return out
}

func toSettings(s domain.Settings) AISettings {
	auto, images, tone, raises := s.AutoTranscribe, s.AutoReadImages, s.AutoTone, s.ToneRaisesPriority
	out := AISettings{Enabled: s.Enabled, DailyCallsPerUser: s.DailyCallsPerUser, AutoTranscribe: &auto, AutoReadImages: &images,
		AutoTone: &tone, ToneRaisesPriority: &raises, Version: s.Version}
	pick := func(f domain.Feature) *uuid.UUID {
		if id, ok := s.Models[f]; ok {
			return &id
		}
		return nil
	}
	out.Models = AIFeatureModels{
		Rewrite: pick(domain.FeatureRewrite), Summary: pick(domain.FeatureSummary), Reply: pick(domain.FeatureReply),
		Copilot: pick(domain.FeatureCopilot), Classify: pick(domain.FeatureClassify), Embedding: pick(domain.FeatureEmbedding),
		Transcription: pick(domain.FeatureTranscription), Vision: pick(domain.FeatureVision), Tone: pick(domain.FeatureTone),
	}
	if s.BudgetCents != nil {
		b := float64(*s.BudgetCents) / 100
		out.MonthlyBudgetUsd = &b
	}
	return out
}

func (s *Server) usedBy(ctx context.Context) (map[uuid.UUID][]AIFeature, error) {
	st, err := s.svc.Settings(ctx)
	if err != nil {
		return nil, err
	}
	used := map[uuid.UUID][]AIFeature{}
	for _, f := range domain.Features {
		if id, ok := st.Models[f]; ok {
			used[id] = append(used[id], AIFeature(f))
		}
	}
	return used, nil
}

// ListAIProviders implements StrictServerInterface.
func (s *Server) ListAIProviders(ctx context.Context, _ ListAIProvidersRequestObject) (ListAIProvidersResponseObject, error) {
	ps, err := s.svc.Providers(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	items := make([]AIProvider, len(ps))
	for i, p := range ps {
		items[i] = toProvider(p)
	}
	return ListAIProviders200JSONResponse{Items: items}, nil
}

// CreateAIProvider implements StrictServerInterface.
func (s *Server) CreateAIProvider(ctx context.Context, req CreateAIProviderRequestObject) (CreateAIProviderResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	in := app.ProviderInput{Kind: domain.Kind(req.Body.Kind), Name: req.Body.Name, Key: req.Body.ApiKey}
	if req.Body.BaseUrl != nil {
		in.BaseURL = *req.Body.BaseUrl
	}
	p, err := s.svc.CreateProvider(ctx, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateAIProvider201JSONResponse(toProvider(p)), nil
}

// UpdateAIProvider implements StrictServerInterface.
func (s *Server) UpdateAIProvider(ctx context.Context, req UpdateAIProviderRequestObject) (UpdateAIProviderResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	p, err := s.svc.UpdateProvider(ctx, req.Id, req.Body.Name, req.Body.BaseUrl, req.Body.ApiKey, req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateAIProvider200JSONResponse(toProvider(p)), nil
}

// DeleteAIProvider implements StrictServerInterface.
func (s *Server) DeleteAIProvider(ctx context.Context, req DeleteAIProviderRequestObject) (DeleteAIProviderResponseObject, error) {
	if err := s.svc.DeleteProvider(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteAIProvider204Response{}, nil
}

// TestAIProvider implements StrictServerInterface.
func (s *Server) TestAIProvider(ctx context.Context, req TestAIProviderRequestObject) (TestAIProviderResponseObject, error) {
	r, err := s.svc.TestProvider(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return TestAIProvider200JSONResponse(toTest(r)), nil
}

// ListAIModels implements StrictServerInterface.
func (s *Server) ListAIModels(ctx context.Context, _ ListAIModelsRequestObject) (ListAIModelsResponseObject, error) {
	ms, err := s.svc.Models(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	used, err := s.usedBy(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	items := make([]AIModel, len(ms))
	for i, m := range ms {
		items[i] = toModel(m, used)
	}
	return ListAIModels200JSONResponse{Items: items}, nil
}

// CreateAIModel implements StrictServerInterface.
func (s *Server) CreateAIModel(ctx context.Context, req CreateAIModelRequestObject) (CreateAIModelResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	m, err := s.svc.CreateModel(ctx, app.ModelInput{
		ProviderID: req.Body.ProviderId, Model: req.Body.Model, Purpose: domain.Purpose(req.Body.Purpose),
		InputPriceMicros: micros(req.Body.InputPricePerMtok), OutputPriceMicros: micros(req.Body.OutputPricePerMtok),
		MinutePriceMicros: micros(req.Body.PricePerMinute), Vision: req.Body.Vision != nil && *req.Body.Vision,
	})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateAIModel201JSONResponse(toModel(m, nil)), nil
}

// UpdateAIModel implements StrictServerInterface.
func (s *Server) UpdateAIModel(ctx context.Context, req UpdateAIModelRequestObject) (UpdateAIModelResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	var in, out, minute *int64
	if req.Body.PricePerMinute != nil {
		v := micros(req.Body.PricePerMinute)
		minute = &v
	}
	if req.Body.InputPricePerMtok != nil {
		v := micros(req.Body.InputPricePerMtok)
		in = &v
	}
	if req.Body.OutputPricePerMtok != nil {
		v := micros(req.Body.OutputPricePerMtok)
		out = &v
	}
	m, err := s.svc.UpdateModel(ctx, req.Id, req.Body.Model, in, out, minute, req.Body.Vision, req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	used, err := s.usedBy(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateAIModel200JSONResponse(toModel(m, used)), nil
}

// DeleteAIModel implements StrictServerInterface.
func (s *Server) DeleteAIModel(ctx context.Context, req DeleteAIModelRequestObject) (DeleteAIModelResponseObject, error) {
	if err := s.svc.DeleteModel(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteAIModel204Response{}, nil
}

// TestAIModel implements StrictServerInterface.
func (s *Server) TestAIModel(ctx context.Context, req TestAIModelRequestObject) (TestAIModelResponseObject, error) {
	r, err := s.svc.TestModel(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return TestAIModel200JSONResponse(toTest(r)), nil
}

// GetAISettings implements StrictServerInterface.
func (s *Server) GetAISettings(ctx context.Context, _ GetAISettingsRequestObject) (GetAISettingsResponseObject, error) {
	st, err := s.svc.Settings(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetAISettings200JSONResponse(toSettings(st)), nil
}

// PutAISettings implements StrictServerInterface.
func (s *Server) PutAISettings(ctx context.Context, req PutAISettingsRequestObject) (PutAISettingsResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	b := req.Body
	in := domain.Settings{Enabled: b.Enabled, DailyCallsPerUser: b.DailyCallsPerUser, Models: map[domain.Feature]uuid.UUID{},
		AutoTranscribe: b.AutoTranscribe != nil && *b.AutoTranscribe, AutoReadImages: b.AutoReadImages != nil && *b.AutoReadImages,
		AutoTone: b.AutoTone != nil && *b.AutoTone, ToneRaisesPriority: b.ToneRaisesPriority != nil && *b.ToneRaisesPriority}
	for f, id := range map[domain.Feature]*uuid.UUID{
		domain.FeatureRewrite: b.Models.Rewrite, domain.FeatureSummary: b.Models.Summary, domain.FeatureReply: b.Models.Reply,
		domain.FeatureCopilot: b.Models.Copilot, domain.FeatureClassify: b.Models.Classify, domain.FeatureEmbedding: b.Models.Embedding,
		domain.FeatureTranscription: b.Models.Transcription, domain.FeatureVision: b.Models.Vision, domain.FeatureTone: b.Models.Tone,
	} {
		if id != nil {
			in.Models[f] = *id
		}
	}
	if b.MonthlyBudgetUsd != nil {
		cents := int64(-1)
		if v := *b.MonthlyBudgetUsd; v >= 0 && v <= 1e7 {
			cents = int64(math.Round(v * 100))
		}
		in.BudgetCents = &cents
	}
	st, err := s.svc.SaveSettings(ctx, in, b.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PutAISettings200JSONResponse(toSettings(st)), nil
}

// ListAIPrompts implements StrictServerInterface.
func (s *Server) ListAIPrompts(ctx context.Context, _ ListAIPromptsRequestObject) (ListAIPromptsResponseObject, error) {
	ps, err := s.svc.Prompts(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	items := make([]AIPrompt, len(ps))
	for i, p := range ps {
		items[i] = AIPrompt{Key: AIPromptKey(p.Key), Content: p.Content, DefaultContent: p.Default, Custom: p.Custom}
	}
	return ListAIPrompts200JSONResponse{Items: items}, nil
}

// PutAIPrompt implements StrictServerInterface.
func (s *Server) PutAIPrompt(ctx context.Context, req PutAIPromptRequestObject) (PutAIPromptResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	if err := s.svc.PutPrompt(ctx, domain.PromptKey(req.Key), req.Body.Content); err != nil {
		return nil, ToHTTP(err)
	}
	return PutAIPrompt204Response{}, nil
}

// ResetAIPrompt implements StrictServerInterface.
func (s *Server) ResetAIPrompt(ctx context.Context, req ResetAIPromptRequestObject) (ResetAIPromptResponseObject, error) {
	if err := s.svc.ResetPrompt(ctx, domain.PromptKey(req.Key)); err != nil {
		return nil, ToHTTP(err)
	}
	return ResetAIPrompt204Response{}, nil
}

func toGroup(g app.UsageGroup) AIUsageGroup {
	return AIUsageGroup{
		Key: g.Key, Calls: g.Calls, Failed: g.Failed, InputTokens: g.InputTokens, OutputTokens: g.OutputTokens,
		CostUsd: usd(g.CostE8), Estimated: g.Estimated, AudioSeconds: &g.AudioSeconds,
	}
}

// GetAIUsage implements StrictServerInterface.
func (s *Server) GetAIUsage(ctx context.Context, req GetAIUsageRequestObject) (GetAIUsageResponseObject, error) {
	month, group := "", ""
	if req.Params.Month != nil {
		month = *req.Params.Month
	}
	if req.Params.Group != nil {
		group = string(*req.Params.Group)
	}
	r, err := s.svc.Usage(ctx, month, group)
	if err != nil {
		return nil, ToHTTP(err)
	}
	items := make([]AIUsageGroup, len(r.Groups))
	for i, g := range r.Groups {
		items[i] = toGroup(g)
	}
	return GetAIUsage200JSONResponse{Month: r.Month, Group: AIUsageReportGroup(r.Group), Items: items, Total: toGroup(r.Total)}, nil
}

// GetAIUsageSummary implements StrictServerInterface.
func (s *Server) GetAIUsageSummary(ctx context.Context, _ GetAIUsageSummaryRequestObject) (GetAIUsageSummaryResponseObject, error) {
	sum, err := s.svc.UsageSummary(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := GetAIUsageSummary200JSONResponse{
		Enabled: sum.Enabled, Month: sum.Month, SpentUsd: usd(sum.SpentE8), BudgetReached: sum.Reached,
		DailyCap: sum.DailyCap, UsedToday: sum.UsedToday,
	}
	if sum.BudgetCents != nil {
		b := float64(*sum.BudgetCents) / 100
		out.MonthlyBudgetUsd = &b
	}
	out.Features.Rewrite = sum.Features[domain.FeatureRewrite]
	out.Features.Summary = sum.Features[domain.FeatureSummary]
	out.Features.Reply = sum.Features[domain.FeatureReply]
	out.Features.Copilot = sum.Features[domain.FeatureCopilot]
	out.Features.Classify = sum.Features[domain.FeatureClassify]
	out.Features.Embedding = sum.Features[domain.FeatureEmbedding]
	transcription := sum.Features[domain.FeatureTranscription]
	out.Features.Transcription = &transcription
	vision := sum.Features[domain.FeatureVision]
	out.Features.Vision = &vision
	return out, nil
}

func requestID(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// AiRewrite implements StrictServerInterface.
func (s *Server) AiRewrite(ctx context.Context, req AiRewriteRequestObject) (AiRewriteResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	text, err := s.svc.Rewrite(ctx, req.Id, req.Body.Text, domain.PromptKey(req.Body.Style), requestID(req.Body.RequestId))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return AiRewrite200JSONResponse{Text: text}, nil
}

// AiSuggestReply implements StrictServerInterface.
func (s *Server) AiSuggestReply(ctx context.Context, req AiSuggestReplyRequestObject) (AiSuggestReplyResponseObject, error) {
	var id *string
	if req.Body != nil {
		id = req.Body.RequestId
	}
	reply, err := s.svc.SuggestReply(ctx, req.Id, requestID(id))
	if err != nil {
		return nil, ToHTTP(err)
	}
	sources := toSources(reply.Sources)
	return AiSuggestReply200JSONResponse{Text: reply.Text, Sources: sources}, nil
}

// AiSummarize implements StrictServerInterface.
func (s *Server) AiSummarize(ctx context.Context, req AiSummarizeRequestObject) (AiSummarizeResponseObject, error) {
	var id *string
	if req.Body != nil {
		id = req.Body.RequestId
	}
	text, err := s.svc.Summarize(ctx, req.Id, requestID(id))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return AiSummarize200JSONResponse{Text: text}, nil
}

func toSources(src []app.Source) []AIReplySource {
	out := make([]AIReplySource, len(src))
	for i, x := range src {
		out[i] = AIReplySource{SourceId: x.ID, Kind: AIReplySourceKind(x.Kind), Title: x.Title}
		if x.URL != "" {
			u := x.URL
			out[i].Url = &u
		}
	}
	return out
}

// AiCopilotHistory implements StrictServerInterface.
func (s *Server) AiCopilotHistory(ctx context.Context, req AiCopilotHistoryRequestObject) (AiCopilotHistoryResponseObject, error) {
	turns, err := s.svc.CopilotHistory(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	items := make([]AICopilotTurn, len(turns))
	for i, t := range turns {
		items[i] = AICopilotTurn{Id: t.ID, Role: AICopilotTurnRole(t.Role), Content: t.Content, Sources: toSources(t.Sources), CreatedAt: t.CreatedAt}
	}
	return AiCopilotHistory200JSONResponse{Items: items}, nil
}

// AiCopilotAsk implements StrictServerInterface.
func (s *Server) AiCopilotAsk(ctx context.Context, req AiCopilotAskRequestObject) (AiCopilotAskResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	ans, err := s.svc.Copilot(ctx, req.Id, req.Body.Message, requestID(req.Body.RequestId))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return AiCopilotAsk200JSONResponse{Text: ans.Text, Sources: toSources(ans.Sources)}, nil
}

// AiCopilotClear implements StrictServerInterface.
func (s *Server) AiCopilotClear(ctx context.Context, req AiCopilotClearRequestObject) (AiCopilotClearResponseObject, error) {
	if err := s.svc.ClearCopilot(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return AiCopilotClear204Response{}, nil
}

// AiProposeFAQ implements StrictServerInterface.
func (s *Server) AiProposeFAQ(ctx context.Context, req AiProposeFAQRequestObject) (AiProposeFAQResponseObject, error) {
	var id *string
	if req.Body != nil {
		id = req.Body.RequestId
	}
	f, err := s.svc.ProposeFAQ(ctx, req.Id, requestID(id))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return AiProposeFAQ200JSONResponse{Question: f.Question, Answer: f.Answer}, nil
}

func toAssistant(a domain.Assistant) AIAssistant {
	configured := a.Configured
	attrs := a.ContactAttributes
	if attrs == nil {
		attrs = []string{}
	}
	return AIAssistant{
		Enabled: a.Enabled, Name: a.Name, Guidelines: a.Guidelines, Guardrails: a.Guardrails,
		HandoffMessage: a.HandoffMessage, ModelId: a.ModelID, MaxReplies: int32(min(max(a.MaxReplies, 0), domain.MaxAssistantReplies)), //nolint:gosec // 0 to 20
		MemorySource: new(AIAssistantMemorySource(a.MemorySource)), MemoryAvoid: &a.MemoryAvoid, ContactAttributes: &attrs,
		Actions: new(toActions(a.Actions)), Configured: &configured, Version: a.Version,
	}
}

func orEmpty(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// toActions is the API form of the assistant's actions (spec 0064).
func toActions(a domain.Actions) AIAssistantActions {
	var out AIAssistantActions
	out.Labels.Enabled, out.Labels.Allowed = a.Labels.Enabled, orEmpty(a.Labels.Allowed)
	out.Priority.Enabled = a.Priority.Enabled
	out.ContactFields.Enabled = a.ContactFields.Enabled
	out.ConversationAttributes.Enabled, out.ConversationAttributes.Allowed = a.ConversationAt.Enabled, orEmpty(a.ConversationAt.Allowed)
	out.Teams.Enabled = a.Teams.Enabled
	out.Teams.Allowed = make([]struct {
		TeamId openapi_types.UUID `json:"team_id"` //nolint:revive // the field of the generated type
		When   string             `json:"when"`
	}, len(a.Teams.Allowed))
	for i, t := range a.Teams.Allowed {
		out.Teams.Allowed[i].TeamId, out.Teams.Allowed[i].When = t.TeamID, t.When
	}
	out.Resolve.Enabled, out.Resolve.Message = a.Resolve.Enabled, a.Resolve.Message
	out.HandoffNote.Enabled = !a.HandoffNote.Off
	return out
}

func fromActions(b AIAssistantActions) domain.Actions {
	out := domain.Actions{
		Labels:         domain.LabelsAction{Enabled: b.Labels.Enabled, Allowed: b.Labels.Allowed},
		Priority:       domain.Toggle{Enabled: b.Priority.Enabled},
		ContactFields:  domain.Toggle{Enabled: b.ContactFields.Enabled},
		ConversationAt: domain.AttributesAction{Enabled: b.ConversationAttributes.Enabled, Allowed: b.ConversationAttributes.Allowed},
		Teams:          domain.TeamsAction{Enabled: b.Teams.Enabled},
		Resolve:        domain.ResolveAction{Enabled: b.Resolve.Enabled, Message: b.Resolve.Message},
		HandoffNote:    domain.NoteAction{Off: !b.HandoffNote.Enabled},
	}
	for _, t := range b.Teams.Allowed {
		out.Teams.Allowed = append(out.Teams.Allowed, domain.TeamChoice{TeamID: t.TeamId, When: t.When})
	}
	return out.Normalize()
}

// fromAssistant reads the settings of a request; the memory settings it leaves out (spec
// 0064) are the ones of base.
func fromAssistant(b AIAssistant, base domain.Assistant) domain.Assistant {
	out := domain.Assistant{
		Enabled: b.Enabled, Name: b.Name, Guidelines: b.Guidelines, Guardrails: b.Guardrails,
		HandoffMessage: b.HandoffMessage, ModelID: b.ModelId, MaxReplies: int(b.MaxReplies),
		MemorySource: base.MemorySource, MemoryAvoid: base.MemoryAvoid, ContactAttributes: base.ContactAttributes,
		Actions: base.Actions,
	}
	if b.Actions != nil {
		out.Actions = fromActions(*b.Actions)
	}
	if b.MemorySource != nil {
		out.MemorySource = string(*b.MemorySource)
	}
	if b.MemoryAvoid != nil {
		out.MemoryAvoid = *b.MemoryAvoid
	}
	if b.ContactAttributes != nil {
		out.ContactAttributes = *b.ContactAttributes
	}
	return out
}

// GetAIAssistant implements StrictServerInterface.
func (s *Server) GetAIAssistant(ctx context.Context, _ GetAIAssistantRequestObject) (GetAIAssistantResponseObject, error) {
	a, err := s.svc.GetAssistant(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetAIAssistant200JSONResponse(toAssistant(a)), nil
}

// PutAIAssistant implements StrictServerInterface.
func (s *Server) PutAIAssistant(ctx context.Context, req PutAIAssistantRequestObject) (PutAIAssistantResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	stored, err := s.svc.GetAssistant(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	a, err := s.svc.SaveAssistant(ctx, fromAssistant(*req.Body, stored), req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PutAIAssistant200JSONResponse(toAssistant(a)), nil
}

// TestAIAssistant implements StrictServerInterface.
func (s *Server) TestAIAssistant(ctx context.Context, req TestAIAssistantRequestObject) (TestAIAssistantResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	turns := make([]domain.TestTurn, len(req.Body.Turns))
	for i, t := range req.Body.Turns {
		turns[i] = domain.TestTurn{Customer: t.Role == AIAssistantTestTurnRoleCustomer, Text: t.Text}
	}
	var memories []string
	if req.Body.Memories != nil {
		memories = *req.Body.Memories
	}
	r, err := s.svc.TestAssistant(ctx, fromAssistant(req.Body.Assistant, domain.DefaultAssistant()), turns, memories, requestID(req.Body.RequestId))
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := TestAIAssistant200JSONResponse{Sources: toSources(r.Sources), CostUsd: usd(r.CostE8)}
	if len(r.Actions) > 0 {
		acts := make([]AIAssistantTestAction, len(r.Actions))
		for i, a := range r.Actions {
			acts[i] = AIAssistantTestAction{Kind: AIAssistantTestActionKind(a.Kind), Name: a.Name, Outcome: AIAssistantTestActionOutcome(a.Outcome)}
			if a.Result != "" {
				res := a.Result
				acts[i].Result = &res
			}
		}
		out.Actions = &acts
	}
	if r.Decision.Handoff {
		reason := AIAssistantTestAnswerReason(r.Decision.Reason)
		out.Action, out.Reason = AIAssistantTestAnswerActionHandoff, &reason
	} else {
		text := r.Decision.Text
		out.Action, out.Text = AIAssistantTestAnswerActionReply, &text
	}
	return out, nil
}

func toReading(r domain.Reading) AIReading {
	out := AIReading{
		AttachmentId: r.AttachmentID, Kind: AIReadingKind(r.Kind), Status: AIReadingStatus(r.Status), Text: r.Text,
		Language: r.Language, Seconds: int32(min(r.Seconds, math.MaxInt32)), UpdatedAt: r.UpdatedAt, //nolint:gosec // capped just before
	}
	if r.Reason != "" {
		reason := r.Reason
		out.Reason = &reason
	}
	return out
}

// ListConversationReadings implements StrictServerInterface (spec 0054).
func (s *Server) ListConversationReadings(ctx context.Context, req ListConversationReadingsRequestObject) (ListConversationReadingsResponseObject, error) {
	rs, err := s.svc.Readings(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	items := make([]AIReading, len(rs))
	for i, r := range rs {
		items[i] = toReading(r)
	}
	return ListConversationReadings200JSONResponse{Items: items}, nil
}

// RequestAttachmentReading implements StrictServerInterface (spec 0054).
func (s *Server) RequestAttachmentReading(ctx context.Context, req RequestAttachmentReadingRequestObject) (RequestAttachmentReadingResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	r, err := s.svc.RequestReading(ctx, req.Id, domain.ReadingKind(req.Body.Kind))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RequestAttachmentReading202JSONResponse(toReading(r)), nil
}
