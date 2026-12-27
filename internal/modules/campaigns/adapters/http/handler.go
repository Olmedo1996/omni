package http

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/campaigns/app"
	"github.com/Olmedo1996/omni/internal/modules/campaigns/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

// Server implements the routes of the contract with the use cases.
type Server struct{ uc *app.Service }

// NewServer builds the server.
func NewServer(uc *app.Service) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

var errCursor = errors.New("campaigns: invalid cursor")

// ToHTTP maps the module's errors to problems.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	if e, ok := listfilter.HTTPError(err); ok {
		return e
	}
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
		return httpx.NewError(http.StatusConflict, "version_conflict", "The campaign changed since you read it.")
	case errors.Is(err, domain.ErrNotEditable):
		return httpx.NewError(http.StatusConflict, "campaign_not_editable", "Only a draft can be changed.")
	case errors.Is(err, domain.ErrInvalidTransition):
		return httpx.NewError(http.StatusConflict, "campaign_invalid_transition", "The campaign cannot do that in its state.")
	case errors.Is(err, errCursor):
		return httpx.NewError(http.StatusUnprocessableEntity, "invalid_cursor", "The cursor is not of this list.")
	}
	return httpx.ServiceUnavailable(err)
}

func campaignOut(c domain.Campaign) Campaign {
	vars := make(map[string]CampaignVariable, len(c.Variables))
	for k, v := range c.Variables {
		var out CampaignVariable
		if v.Field != "" {
			f := v.Field
			out.Field = &f
		} else {
			t := v.Text
			out.Text = &t
		}
		vars[k] = out
	}
	return Campaign{Id: c.ID, Name: c.Name, InboxId: c.InboxID, Channel: CampaignChannel(c.Channel), TemplateName: c.TemplateName,
		TemplateLanguage: c.TemplateLang, EmailSubject: c.EmailSubject, EmailBody: c.EmailBody, Variables: vars, AudienceFilter: c.AudienceFilter, ConsentMode: ConsentMode(c.ConsentMode),
		RatePerMinute: c.RatePerMinute, Status: CampaignStatus(c.Status), ScheduledAt: c.ScheduledAt, StartedAt: c.StartedAt,
		FinishedAt: c.FinishedAt, PauseReason: c.PauseReason, FailuresInRow: c.FailuresInRow, CreatedBy: c.CreatedBy,
		Version: c.Version, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

func draftIn(b CampaignDraft) domain.Draft {
	d := domain.Draft{Name: b.Name, InboxID: b.InboxId, TemplateName: deref(b.TemplateName), TemplateLang: deref(b.TemplateLanguage),
		EmailSubject: deref(b.EmailSubject), EmailBody: deref(b.EmailBody)}
	if b.Channel != nil {
		d.Channel = domain.Channel(*b.Channel)
	}
	if b.AudienceFilter != nil {
		d.AudienceFilter = *b.AudienceFilter
	}
	if b.ConsentMode != nil {
		d.ConsentMode = domain.ConsentMode(*b.ConsentMode)
	}
	if b.RatePerMinute != nil {
		d.RatePerMinute = *b.RatePerMinute
	}
	if b.Variables != nil {
		d.Variables = make(map[string]domain.Variable, len(*b.Variables))
		for k, v := range *b.Variables {
			var x domain.Variable
			if v.Text != nil {
				x.Text = *v.Text
			}
			if v.Field != nil {
				x.Field = *v.Field
			}
			d.Variables[k] = x
		}
	}
	return d
}

func encodeCursor(c domain.Campaign) string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()))
}

func decodeCursor(s *string) (*app.Cursor, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(*s)
	if err != nil {
		return nil, errCursor
	}
	at, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return nil, errCursor
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return nil, errCursor
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return nil, errCursor
	}
	return &app.Cursor{CreatedAt: t, ID: u}, nil
}

func limitOf(l *int) int {
	if l == nil {
		return 0
	}
	return *l
}

// ListCampaigns implements StrictServerInterface.
func (s *Server) ListCampaigns(ctx context.Context, r ListCampaignsRequestObject) (ListCampaignsResponseObject, error) {
	after, err := decodeCursor(r.Params.Cursor)
	if err != nil {
		return nil, ToHTTP(err)
	}
	list, more, err := s.uc.List(ctx, after, limitOf(r.Params.Limit))
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := CampaignList{Items: make([]Campaign, 0, len(list))}
	for _, c := range list {
		out.Items = append(out.Items, campaignOut(c))
	}
	if more && len(list) > 0 {
		next := encodeCursor(list[len(list)-1])
		out.NextCursor = &next
	}
	return ListCampaigns200JSONResponse(out), nil
}

// CreateCampaign implements StrictServerInterface.
func (s *Server) CreateCampaign(ctx context.Context, r CreateCampaignRequestObject) (CreateCampaignResponseObject, error) {
	c, err := s.uc.Create(ctx, draftIn(*r.Body))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateCampaign201JSONResponse(campaignOut(c)), nil
}

// GetCampaign implements StrictServerInterface.
func (s *Server) GetCampaign(ctx context.Context, r GetCampaignRequestObject) (GetCampaignResponseObject, error) {
	c, err := s.uc.Get(ctx, r.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetCampaign200JSONResponse(campaignOut(c)), nil
}

// UpdateCampaign implements StrictServerInterface.
func (s *Server) UpdateCampaign(ctx context.Context, r UpdateCampaignRequestObject) (UpdateCampaignResponseObject, error) {
	b := r.Body
	d := draftIn(CampaignDraft{Name: b.Name, InboxId: b.InboxId, Channel: b.Channel, TemplateName: b.TemplateName,
		TemplateLanguage: b.TemplateLanguage, EmailSubject: b.EmailSubject, EmailBody: b.EmailBody, Variables: b.Variables, AudienceFilter: b.AudienceFilter, ConsentMode: b.ConsentMode,
		RatePerMinute: b.RatePerMinute})
	c, err := s.uc.Update(ctx, r.Id, d, b.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateCampaign200JSONResponse(campaignOut(c)), nil
}

// DeleteCampaign implements StrictServerInterface.
func (s *Server) DeleteCampaign(ctx context.Context, r DeleteCampaignRequestObject) (DeleteCampaignResponseObject, error) {
	if err := s.uc.Delete(ctx, r.Id, r.Params.Version); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteCampaign204Response{}, nil
}

// ChangeCampaignStatus implements StrictServerInterface.
func (s *Server) ChangeCampaignStatus(ctx context.Context, r ChangeCampaignStatusRequestObject) (ChangeCampaignStatusResponseObject, error) {
	b := r.Body
	var (
		c   domain.Campaign
		err error
	)
	switch b.Action {
	case Schedule:
		c, err = s.uc.Schedule(ctx, r.Id, b.ScheduledAt, b.Version)
	case Pause:
		c, err = s.uc.Pause(ctx, r.Id, b.Version)
	case Resume:
		c, err = s.uc.Resume(ctx, r.Id, b.Version)
	case Cancel:
		c, err = s.uc.Cancel(ctx, r.Id, b.Version)
	default:
		err = &domain.ValidationError{Fields: []domain.FieldError{{Field: "action", Code: "invalid"}}}
	}
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ChangeCampaignStatus200JSONResponse(campaignOut(c)), nil
}

// PreviewCampaignAudience implements StrictServerInterface.
func (s *Server) PreviewCampaignAudience(ctx context.Context, r PreviewCampaignAudienceRequestObject) (PreviewCampaignAudienceResponseObject, error) {
	var filter string
	var (
		mode domain.ConsentMode
		ch   domain.Channel
	)
	if r.Body != nil {
		if r.Body.Channel != nil {
			ch = domain.Channel(*r.Body.Channel)
		}
		if r.Body.AudienceFilter != nil {
			filter = *r.Body.AudienceFilter
		}
		if r.Body.ConsentMode != nil {
			mode = domain.ConsentMode(*r.Body.ConsentMode)
		}
	}
	p, err := s.uc.AudiencePreview(ctx, filter, ch, mode)
	if err != nil {
		return nil, ToHTTP(err)
	}
	n := p.Counts
	return PreviewCampaignAudience200JSONResponse(AudiencePreview{Total: n.Total, Blocked: n.Blocked, NoPhone: n.NoPhone,
		NoEmail: n.NoEmail, Granted: n.Granted, Unknown: n.Unknown, Revoked: n.Revoked, Receivers: p.Receivers}), nil
}

// GetCampaignReport implements StrictServerInterface.
func (s *Server) GetCampaignReport(ctx context.Context, r GetCampaignReportRequestObject) (GetCampaignReportResponseObject, error) {
	c, rep, err := s.uc.Report(ctx, r.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	reasons := rep.Reasons
	if reasons == nil {
		reasons = map[string]int{}
	}
	return GetCampaignReport200JSONResponse(CampaignReport{Campaign: campaignOut(c), Total: rep.Total, Pending: rep.Pending,
		Sending: rep.Sending, Sent: rep.Sent, Failed: rep.Failed, Skipped: rep.Skipped, Delivered: rep.Delivered, Read: rep.Read,
		Replied: rep.Replied, Reasons: reasons}), nil
}

// ListCampaignRecipients implements StrictServerInterface.
func (s *Server) ListCampaignRecipients(ctx context.Context, r ListCampaignRecipientsRequestObject) (ListCampaignRecipientsResponseObject, error) {
	after := uuid.Nil
	if c := r.Params.Cursor; c != nil && *c != "" {
		raw, err := base64.RawURLEncoding.DecodeString(*c)
		if err != nil {
			return nil, ToHTTP(errCursor)
		}
		if after, err = uuid.ParseBytes(raw); err != nil {
			return nil, ToHTTP(errCursor)
		}
	}
	state := ""
	if r.Params.State != nil {
		state = string(*r.Params.State)
	}
	list, more, err := s.uc.Recipients(ctx, r.Id, after, state, limitOf(r.Params.Limit))
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := CampaignRecipientList{Items: make([]CampaignRecipient, 0, len(list))}
	for _, l := range list {
		item := CampaignRecipient{Id: l.ID, ContactId: l.ContactID, ContactName: l.ContactName, Status: CampaignRecipientStatus(l.Status),
			ConversationId: l.ConversationID, SentAt: l.SentAt, Delivery: l.Delivery, Replied: l.Replied}
		if l.Reason != "" {
			reason := l.Reason
			item.Reason = &reason
		}
		out.Items = append(out.Items, item)
	}
	if more && len(list) > 0 {
		next := base64.RawURLEncoding.EncodeToString([]byte(list[len(list)-1].ID.String()))
		out.NextCursor = &next
	}
	return ListCampaignRecipients200JSONResponse(out), nil
}

func marketingOut(k domain.Keywords) MarketingSettings {
	return MarketingSettings{OptOutWords: nonNil(k.OptOut), OptOutReply: k.OptOutReply, OptInWords: nonNil(k.OptIn),
		OptInReply: k.OptInReply, Version: k.Version}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// GetMarketingSettings implements StrictServerInterface.
func (s *Server) GetMarketingSettings(ctx context.Context, _ GetMarketingSettingsRequestObject) (GetMarketingSettingsResponseObject, error) {
	k, err := s.uc.Keywords(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetMarketingSettings200JSONResponse(marketingOut(k)), nil
}

// SaveMarketingSettings implements StrictServerInterface.
func (s *Server) SaveMarketingSettings(ctx context.Context, r SaveMarketingSettingsRequestObject) (SaveMarketingSettingsResponseObject, error) {
	b := r.Body
	k, err := s.uc.SaveKeywords(ctx, domain.Keywords{OptOut: b.OptOutWords, OptOutReply: b.OptOutReply, OptIn: b.OptInWords,
		OptInReply: b.OptInReply}, b.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SaveMarketingSettings200JSONResponse(marketingOut(k)), nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
