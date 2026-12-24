package app

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/csat/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// PublicSurvey is what the public page shows of a survey: never the conversation.
type PublicSurvey struct {
	Company   string
	Open      bool
	ExpiresAt time.Time
	Response  *domain.Response
}

// Public reads the survey of a link token. domain.ErrNotFound for a token that names no
// survey (malformed, of another company, deleted).
func (s *Service) Public(ctx context.Context, raw string) (PublicSurvey, error) {
	var out PublicSurvey
	err := s.byToken(ctx, raw, func(ctx context.Context, tenant uuid.UUID, sv domain.Survey) error {
		name, err := s.d.Repo.TenantName(ctx, tenant)
		if err != nil {
			return err
		}
		out = PublicSurvey{Company: name, Open: sv.Open(s.now()), ExpiresAt: sv.ExpiresAt, Response: sv.Response}
		return nil
	})
	return out, err
}

// AnswerPublic stores the customer's answer through the link (§4). domain.ErrClosed once the
// survey closed.
func (s *Service) AnswerPublic(ctx context.Context, raw string, a domain.Answer) (PublicSurvey, error) {
	a, err := a.Normalize()
	if err != nil {
		return PublicSurvey{}, err
	}
	var out PublicSurvey
	err = s.byToken(ctx, raw, func(ctx context.Context, tenant uuid.UUID, sv domain.Survey) error {
		r, err := s.answer(ctx, sv, a)
		if err != nil {
			return err
		}
		name, err := s.d.Repo.TenantName(ctx, tenant)
		if err != nil {
			return err
		}
		out = PublicSurvey{Company: name, Open: true, ExpiresAt: sv.ExpiresAt, Response: &r}
		return nil
	})
	return out, err
}

// byToken opens the transaction of the token's company and reads its survey. The company
// comes from the token, and the survey must also be found under it with the token's hash.
func (s *Service) byToken(ctx context.Context, raw string, fn func(ctx context.Context, tenant uuid.UUID, sv domain.Survey) error) error {
	tok, err := domain.ParseToken(raw)
	if err != nil {
		return domain.ErrNotFound
	}
	ctx = ptenancy.WithTenantID(ctx, tok.Tenant)
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		sv, err := s.d.Repo.SurveyByToken(ctx, tok.Hash)
		if err != nil {
			return err
		}
		return fn(ctx, tok.Tenant, sv)
	})
}

// answer stores a, records the rating in the conversation's history and lets rules react,
// in the transaction of ctx.
func (s *Service) answer(ctx context.Context, sv domain.Survey, a domain.Answer) (domain.Response, error) {
	now := s.now()
	if !sv.Open(now) {
		return domain.Response{}, domain.ErrClosed
	}
	r, err := s.d.Repo.Answer(ctx, sv.ID, a, now)
	if err != nil {
		return domain.Response{}, err
	}
	responses.Add(ctx, 1)
	// The history shows a new rating, not the same one sent twice.
	if sv.Response != nil && sv.Response.Rating == r.Rating && sv.Response.Comment == r.Comment {
		return r, nil
	}
	if err := s.d.Conversations.Line(ctx, Line{Conversation: sv.ConversationID, Kind: LineReceived, Survey: sv.ID,
		Reason: strconv.Itoa(r.Rating), Rating: r.Rating, At: now}); err != nil {
		return r, err
	}
	return r, s.publishRating(ctx, sv, r)
}

// ConversationSurveys returns the surveys of a conversation the person may see, newest first.
func (s *Service) ConversationSurveys(ctx context.Context, conversation uuid.UUID) ([]domain.Survey, error) {
	if _, err := s.d.Auth.Member(ctx); err != nil {
		return nil, err
	}
	var out []domain.Survey
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ok, err := s.d.Conversations.CanSee(ctx, conversation)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		out, err = s.d.Repo.ConversationSurveys(ctx, conversation)
		return err
	})
	return out, err
}

// MaxReportDays is the longest range of the report.
const MaxReportDays = 366

// ReportQuery is what the report asks for: a range of days in the company's time zone, both
// included, and the filters (§9).
type ReportQuery struct {
	From, To string
	Inbox    *uuid.UUID
	Team     *uuid.UUID
	Agent    *uuid.UUID
	Rating   *int
}

// Report is the report of a range.
type Report struct {
	From, To, TimeZone string
	Figures            domain.Figures
}

// filter turns q into the instants of its days in the company's time zone, in the
// transaction of ctx.
func (s *Service) filter(ctx context.Context, tenant uuid.UUID, q ReportQuery) (Filter, string, error) {
	zone, err := s.d.Repo.TenantTimeZone(ctx, tenant)
	if err != nil {
		return Filter{}, "", err
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	from, errF := time.ParseInLocation(time.DateOnly, q.From, loc)
	to, errT := time.ParseInLocation(time.DateOnly, q.To, loc)
	var bad []domain.FieldError
	if errF != nil {
		bad = append(bad, domain.FieldError{Field: "from", Code: "invalid"})
	}
	if errT != nil {
		bad = append(bad, domain.FieldError{Field: "to", Code: "invalid"})
	}
	if errF == nil && errT == nil && (to.Before(from) || to.Sub(from) > (MaxReportDays-1)*24*time.Hour+time.Hour) {
		bad = append(bad, domain.FieldError{Field: "to", Code: "invalid_range"})
	}
	if q.Rating != nil && (*q.Rating < 1 || *q.Rating > 5) {
		bad = append(bad, domain.FieldError{Field: "rating", Code: "out_of_range"})
	}
	if len(bad) > 0 {
		return Filter{}, "", &domain.ValidationError{Fields: bad}
	}
	f := Filter{Since: from, Until: time.Date(to.Year(), to.Month(), to.Day()+1, 0, 0, 0, 0, loc)}
	if q.Inbox != nil {
		f.Inboxes = []uuid.UUID{*q.Inbox}
	}
	if q.Team != nil {
		f.Teams = []uuid.UUID{*q.Team}
	}
	if q.Agent != nil {
		f.Agents = []uuid.UUID{*q.Agent}
	}
	if q.Rating != nil {
		f.Ratings = []int{*q.Rating}
	}
	return f, loc.String(), nil
}

// Report returns the figures of a range (reports.read): the surveys sent in it and their
// answers.
func (s *Service) Report(ctx context.Context, q ReportQuery) (Report, error) {
	a, err := s.d.Auth.Reports(ctx)
	if err != nil {
		return Report{}, err
	}
	return s.report(ctx, a, q)
}

// MyReport returns the figures of the surveys of the person's own resolutions.
func (s *Service) MyReport(ctx context.Context, q ReportQuery) (Report, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return Report{}, err
	}
	me := a.UserID
	q.Agent, q.Team, q.Inbox, q.Rating = &me, nil, nil, nil
	return s.report(ctx, a, q)
}

func (s *Service) report(ctx context.Context, a Actor, q ReportQuery) (Report, error) {
	var out Report
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		f, zone, err := s.filter(ctx, a.TenantID, q)
		if err != nil {
			return err
		}
		f.Ratings = nil // the figures count every rating
		fig, err := s.d.Repo.Figures(ctx, f)
		if err != nil {
			return err
		}
		out = Report{From: q.From, To: q.To, TimeZone: zone, Figures: fig}
		return nil
	})
	return out, err
}

// MaxPage and MaxExport bound the list of responses and the CSV.
const (
	MaxPage   = 100
	MaxExport = 10000
)

// Responses returns the responses of a range, newest survey first, after a cursor.
func (s *Service) Responses(ctx context.Context, q ReportQuery, after *Cursor, limit int) ([]ResponseLine, error) {
	a, err := s.d.Auth.Reports(ctx)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > MaxExport {
		limit = MaxPage
	}
	var out []ResponseLine
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		f, _, err := s.filter(ctx, a.TenantID, q)
		if err != nil {
			return err
		}
		out, err = s.d.Repo.Responses(ctx, f, after, limit)
		return err
	})
	return out, err
}
