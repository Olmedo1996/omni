package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/Olmedo1996/omni/internal/modules/privacy/app"
	"github.com/Olmedo1996/omni/internal/modules/privacy/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body: ten rules and a test text.
const MaxBodyBytes = 64 << 10

// UseCases are the use cases as the handler needs them (*app.Service).
type UseCases interface {
	GetSettings(ctx context.Context) (app.Settings, error)
	SaveSettings(ctx context.Context, in app.Settings) (app.Settings, error)
	Test(ctx context.Context, text string, builtins []string, custom []domain.CustomRule) (string, []string, error)
	StartReview(ctx context.Context) (app.Review, error)
	LatestReview(ctx context.Context) (app.Review, bool, error)
	// Spec 0085.
	GetRetention(ctx context.Context) (app.RetentionSettings, error)
	SaveRetention(ctx context.Context, r domain.Retention, version int) (app.RetentionSettings, error)
	PreviewRetention(ctx context.Context, r domain.Retention) (int64, int64, error)
}

// Server implements the generated StrictServerInterface for the privacy tag.
type Server struct{ uc UseCases }

// NewServer returns the privacy HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors of the use cases. An *httpx.Error passes as it is.
func ToHTTP(err error) error {
	var he *httpx.Error
	var pe *domain.PatternError
	var rl *app.RateLimitedError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &pe):
		return httpx.Validation(httpx.FieldError{Field: fmt.Sprintf("custom.%d.pattern", pe.Index), Code: "invalid_pattern"})
	case errors.As(err, &rl):
		return httpx.RateLimited(rl.RetryAfter)
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{app.ErrVersionConflict, http.StatusConflict, "version_conflict", "Someone else changed the rules. Reload them."},
		{app.ErrReviewRunning, http.StatusConflict, "review_running", "A review of the history is already running."},
		{app.ErrTextTooLong, http.StatusUnprocessableEntity, "text_too_long", "The text to try is too long."},
		{domain.ErrTooManyRules, http.StatusUnprocessableEntity, "too_many_rules", "A company has at most 10 rules of its own."},
		{domain.ErrInvalidName, http.StatusUnprocessableEntity, "invalid_name", "Every rule needs a name of up to 60 characters."},
		{domain.ErrUnknownRule, http.StatusUnprocessableEntity, httpx.CodeValidationFailed, "Unknown rule."},
		{domain.ErrRetentionRange, http.StatusUnprocessableEntity, "out_of_range", "Conversations are kept 30 to 3650 days, files 7 to 3650."},
		{domain.ErrKeepTag, http.StatusUnprocessableEntity, "invalid_tag", "The tag has up to 32 characters, without control characters."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func toWire(st app.Settings) PrivacySettings {
	out := PrivacySettings{Rules: make([]PrivacyRule, len(st.Builtins)), Custom: make([]PrivacyCustomRule, len(st.Custom)), Version: st.Version}
	for i, b := range st.Builtins {
		out.Rules[i] = PrivacyRule(b)
	}
	for i, c := range st.Custom {
		out.Custom[i] = PrivacyCustomRule{Id: &c.ID, Name: c.Name, Pattern: c.Pattern}
	}
	return out
}

func fromWire(rules []PrivacyRule, custom []PrivacyCustomRule) ([]string, []domain.CustomRule) {
	b := make([]string, len(rules))
	for i, r := range rules {
		b[i] = string(r)
	}
	c := make([]domain.CustomRule, len(custom))
	for i, r := range custom {
		c[i] = domain.CustomRule{Name: r.Name, Pattern: r.Pattern}
		if r.Id != nil {
			c[i].ID = *r.Id
		}
	}
	return b, c
}

// GetPrivacySettings implements StrictServerInterface.
func (s *Server) GetPrivacySettings(ctx context.Context, _ GetPrivacySettingsRequestObject) (GetPrivacySettingsResponseObject, error) {
	st, err := s.uc.GetSettings(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetPrivacySettings200JSONResponse(toWire(st)), nil
}

// PutPrivacySettings implements StrictServerInterface.
func (s *Server) PutPrivacySettings(ctx context.Context, req PutPrivacySettingsRequestObject) (PutPrivacySettingsResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	b, c := fromWire(req.Body.Rules, req.Body.Custom)
	st, err := s.uc.SaveSettings(ctx, app.Settings{Builtins: b, Custom: c, Version: req.Body.Version})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PutPrivacySettings200JSONResponse(toWire(st)), nil
}

// TestPrivacyRules implements StrictServerInterface.
func (s *Server) TestPrivacyRules(ctx context.Context, req TestPrivacyRulesRequestObject) (TestPrivacyRulesResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	b, c := fromWire(req.Body.Rules, req.Body.Custom)
	text, found, err := s.uc.Test(ctx, req.Body.Text, b, c)
	if err != nil {
		return nil, ToHTTP(err)
	}
	if found == nil {
		found = []string{}
	}
	return TestPrivacyRules200JSONResponse(PrivacyTestResult{Text: text, Found: found}), nil
}

func reviewToWire(r app.Review) PrivacyHistoryReview {
	return PrivacyHistoryReview{
		Id: r.ID, Status: PrivacyHistoryReviewStatus(r.Status), Stage: PrivacyHistoryReviewStage(r.Stage),
		Scanned: r.Scanned, Changed: r.Changed, ChangedOther: r.ChangedOther,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, FinishedAt: r.FinishedAt,
	}
}

// GetPrivacyHistoryReview implements StrictServerInterface.
func (s *Server) GetPrivacyHistoryReview(ctx context.Context, _ GetPrivacyHistoryReviewRequestObject) (GetPrivacyHistoryReviewResponseObject, error) {
	r, found, err := s.uc.LatestReview(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := PrivacyHistoryReviewState{}
	if found {
		w := reviewToWire(r)
		out.Review = &w
	}
	return GetPrivacyHistoryReview200JSONResponse(out), nil
}

// StartPrivacyHistoryReview implements StrictServerInterface.
func (s *Server) StartPrivacyHistoryReview(ctx context.Context, _ StartPrivacyHistoryReviewRequestObject) (StartPrivacyHistoryReviewResponseObject, error) {
	r, err := s.uc.StartReview(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return StartPrivacyHistoryReview202JSONResponse(reviewToWire(r)), nil
}
