// This file serves the public API of the web chat widget (spec 0028 §7): /widget/v1,
// called by the script on the customer's site (only POST /session, with CORS) and by the
// widget page in its iframe (every other call, from the widget origin). It is outside
// the OpenAPI contract of the dashboard: its client is the widget app, not api-client.

package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webchat/app"
	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

// Headers of the public API.
const (
	HeaderKey = "X-Omni-Widget"
	// MaxBody is the largest request body: a message of 4 000 characters fits in it.
	MaxBody = 32 << 10
)

// Rate limit policies (spec 0028 §6 and §11).
const (
	PolicySessionIP = "widget_session_ip"
	PolicyMessage   = "widget_message"
	PolicyCall      = "widget_call"
	PolicyUpload    = "widget_upload"
)

// Limits are the policies of the widget, for the keyed limiter.
func Limits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{
		PolicySessionIP: {Rate: 60, Period: time.Minute},
		PolicyMessage:   {Rate: 30, Period: time.Minute},
		PolicyCall:      {Rate: 300, Period: time.Minute},
		PolicyUpload:    {Rate: 20, Period: time.Minute},
	}
}

// Limiter spends one event of value under a policy.
type Limiter interface {
	Allow(ctx context.Context, policy, value string) (allowed bool, retryAfter time.Duration)
}

// Files reads and serves the files of visitors (spec 0029): the attachments module. Its
// errors are problems as they go to the visitor.
type Files interface {
	// Upload reads the file of the request and stores it as an upload of the visitor.
	Upload(w http.ResponseWriter, r *http.Request, s app.UploadScope) (app.File, error)
	// Serve writes the file to w if the scope's check lets the visitor see it.
	Serve(w http.ResponseWriter, r *http.Request, s app.ReadScope, id uuid.UUID) error
}

// Server serves /widget/v1.
type Server struct {
	Svc *app.Service
	// Files, when set, serves the uploads and downloads of visitors.
	Files Files
	// Origin is scheme://host of the widget: the only origin of the iframe calls.
	Origin         string
	Limiter        Limiter
	TrustedProxies []netip.Prefix
	Logger         *slog.Logger
}

// Mount registers the public routes on r. ws serves GET /widget/v1/ws (the realtime
// module's visitor socket); nil leaves it out.
func (s *Server) Mount(r chi.Router, ws http.Handler) {
	r.Route("/widget/v1", func(r chi.Router) {
		r.Use(noStore)
		r.Options("/session", s.preflight)
		r.Post("/session", s.session)
		r.Group(func(r chi.Router) {
			r.Use(s.fromWidget)
			r.Get("/conversation", s.conversation)
			r.Post("/messages", s.send)
			r.Patch("/contact", s.contact)
			r.Post("/identify", s.identify)
			r.Post("/seen", s.seen)
			r.Post("/typing", s.typing)
			r.Put("/messages/{id}/reaction", s.react)
			r.Put("/surveys/{id}", s.answerSurvey)
			r.Post("/conversation/resolve", s.resolve)
			r.Post("/session/revoke", s.revoke)
			if s.Files != nil {
				r.Post("/uploads", s.upload)
				r.Get("/attachments/{id}/content", s.content)
			}
			if ws != nil {
				r.Get("/ws", ws.ServeHTTP)
			}
		})
	})
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// fromWidget lets through only the calls of the widget page: a browser sends Origin on
// every cross-origin request, so any other site is refused here. Requests without
// Origin come from the same origin or from no browser, where the token is what counts.
func (s *Server) fromWidget(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && o != s.Origin {
			rejected(r.Context(), "origin")
			s.fail(w, r, domain.ErrOriginNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// preflight answers the CORS check of the session call. Any site gets it: the session
// itself checks the Origin against the widget's sites and answers 403 to the others.
func (s *Server) preflight(w http.ResponseWriter, r *http.Request) {
	if !corsHeaders(w, r) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Methods", "POST")
	h.Set("Access-Control-Allow-Headers", "Content-Type, "+HeaderKey)
	h.Set("Access-Control-Max-Age", "600")
	w.WriteHeader(http.StatusNoContent)
}

// corsHeaders lets the page of origin read the answer. No credentials: the widget uses no
// cookies, its token travels in a header.
func corsHeaders(w http.ResponseWriter, r *http.Request) bool {
	o := r.Header.Get("Origin")
	if _, ok := domain.OriginHost(o); !ok {
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", o)
	w.Header().Add("Vary", "Origin")
	return true
}

type sessionRequest struct {
	Token   string `json:"token"`
	PageURL string `json:"page_url"`
	Locale  string `json:"locale"`
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !corsHeaders(w, r) {
		rejected(ctx, "origin")
		s.fail(w, r, domain.ErrOriginNotAllowed)
		return
	}
	if IsBot(r.UserAgent()) {
		rejected(ctx, "bot")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !s.allow(w, r, PolicySessionIP, httpx.ClientIP(r, s.TrustedProxies).String()) {
		return
	}
	var in sessionRequest
	if !s.decode(w, r, &in) {
		return
	}
	out, err := s.Svc.OpenSession(ctx, app.SessionInput{
		Key: r.Header.Get(HeaderKey), Origin: r.Header.Get("Origin"), Token: in.Token,
		Meta: domain.Meta{PageURL: in.PageURL, Locale: in.Locale, Browser: Browser(r.UserAgent())},
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	result := "renewed"
	if out.Token != "" {
		result = "new"
	}
	countSession(ctx, result)
	s.json(w, http.StatusOK, toSession(out, s.Origin))
}

func (s *Server) caller(r *http.Request) app.Caller {
	tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return app.Caller{Key: r.Header.Get(HeaderKey), Origin: r.Header.Get("Origin"), Token: strings.TrimSpace(tok)}
}

func (s *Server) conversation(w http.ResponseWriter, r *http.Request) {
	c := s.caller(r)
	if !s.allow(w, r, PolicyCall, c.Token) {
		return
	}
	var before int64
	if v := r.URL.Query().Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			s.fail(w, r, httpx.BadRequest("before must be a sequence number"))
			return
		}
		before = n
	}
	t, err := s.Svc.GetThread(r.Context(), c, before)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.json(w, http.StatusOK, toThread(t))
}

type sendRequest struct {
	ClientMessageID uuid.UUID   `json:"client_message_id"`
	Body            string      `json:"body"`
	PageURL         string      `json:"page_url"`
	AttachmentIDs   []uuid.UUID `json:"attachment_ids"`
	// ReplyTo is the message the visitor quotes (spec 0055).
	ReplyTo *uuid.UUID `json:"reply_to_message_id"`
	// Option is the option of a message with options the visitor tapped (spec 0062); body
	// is its title.
	Option *struct {
		MessageID uuid.UUID `json:"message_id"`
		Key       string    `json:"key"`
	} `json:"option"`
}

func (s *Server) send(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := s.caller(r)
	if !s.allow(w, r, PolicyMessage, c.Token) {
		return
	}
	var in sendRequest
	if !s.decode(w, r, &in) {
		return
	}
	send := app.SendInput{
		ClientMessageID: in.ClientMessageID, Body: in.Body, Files: in.AttachmentIDs, ReplyTo: in.ReplyTo,
		Meta: domain.Meta{PageURL: in.PageURL, Browser: Browser(r.UserAgent())},
	}
	if o := in.Option; o != nil && o.MessageID != uuid.Nil && len(o.Key) <= 2 {
		send.Option = &app.OptionPick{MessageID: o.MessageID, Key: o.Key}
	}
	out, err := s.Svc.Send(ctx, c, send)
	if err != nil {
		countMessage(ctx, "rejected")
		s.fail(w, r, err)
		return
	}
	resp := sentResponse{AskEmail: out.AskEmail}
	if out.Ignored {
		countMessage(ctx, "ignored")
	} else {
		countMessage(ctx, "sent")
		m := toMessage(out.Message, nil)
		resp.Message, resp.ConversationID = &m, &out.ConversationID
	}
	s.json(w, http.StatusCreated, resp)
}

// upload stores a file the visitor attaches (spec 0029 §4); the message that carries it
// comes after.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	c := s.caller(r)
	if !s.allow(w, r, PolicyUpload, c.Token) {
		return
	}
	sc, err := s.Svc.Uploader(r.Context(), c)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f, err := s.Files.Upload(w, r, sc)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.json(w, http.StatusCreated, toFile(f))
}

// content serves a file of the visitor's conversation or one of its own uploads.
func (s *Server) content(w http.ResponseWriter, r *http.Request) {
	c := s.caller(r)
	if !s.allow(w, r, PolicyCall, c.Token) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, httpx.NewError(http.StatusNotFound, "not_found", ""))
		return
	}
	sc, err := s.Svc.Reader(r.Context(), c)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.Files.Serve(w, r, sc, id); err != nil {
		s.fail(w, r, err)
	}
}

type contactRequest struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Prechat bool   `json:"prechat"`
}

func (s *Server) contact(w http.ResponseWriter, r *http.Request) {
	c := s.caller(r)
	if !s.allow(w, r, PolicyCall, c.Token) {
		return
	}
	var in contactRequest
	if !s.decode(w, r, &in) {
		return
	}
	st, err := s.Svc.UpdateContact(r.Context(), c, app.ContactInput{Name: in.Name, Email: in.Email, Phone: in.Phone, Prechat: in.Prechat})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.json(w, http.StatusOK, toVisitor(st))
}

type identifyRequest struct {
	Identifier     string `json:"identifier"`
	IdentifierHash string `json:"identifier_hash"`
	Name           string `json:"name"`
	Email          string `json:"email"`
	Phone          string `json:"phone"`
	// ClaimsHash signs identifier, email and phone together (spec 0065).
	ClaimsHash string `json:"claims_hash"`
}

func (s *Server) identify(w http.ResponseWriter, r *http.Request) {
	c := s.caller(r)
	if !s.allow(w, r, PolicyCall, c.Token) {
		return
	}
	var in identifyRequest
	if !s.decode(w, r, &in) {
		return
	}
	st, err := s.Svc.Identify(r.Context(), c, app.IdentifyInput{
		Identifier: in.Identifier, Hash: in.IdentifierHash, Name: in.Name, Email: in.Email, Phone: in.Phone,
		ClaimsHash: in.ClaimsHash,
	})
	if errors.Is(err, domain.ErrIdentityRequired) {
		rejected(r.Context(), "hmac")
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.json(w, http.StatusOK, toVisitor(st))
}

type seenRequest struct {
	Seq int64 `json:"seq"`
}

func (s *Server) seen(w http.ResponseWriter, r *http.Request) {
	c := s.caller(r)
	if !s.allow(w, r, PolicyCall, c.Token) {
		return
	}
	var in seenRequest
	if !s.decode(w, r, &in) {
		return
	}
	if err := s.Svc.MarkSeen(r.Context(), c, in.Seq); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type reactRequest struct {
	Emoji string `json:"emoji"`
}

// react puts, changes or removes the visitor's reaction to a message of the company.
func (s *Server) react(w http.ResponseWriter, r *http.Request) {
	c := s.caller(r)
	if !s.allow(w, r, PolicyCall, c.Token) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, domain.ErrNotFound)
		return
	}
	var in reactRequest
	if !s.decode(w, r, &in) {
		return
	}
	if err := s.Svc.React(r.Context(), c, id, in.Emoji); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type surveyRequest struct {
	Rating  int    `json:"rating"`
	Comment string `json:"comment"`
}

// answerSurvey stores the visitor's answer to a satisfaction survey from the card in the chat
// (spec 0079).
func (s *Server) answerSurvey(w http.ResponseWriter, r *http.Request) {
	c := s.caller(r)
	if !s.allow(w, r, PolicyCall, c.Token) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, domain.ErrNotFound)
		return
	}
	var in surveyRequest
	if !s.decode(w, r, &in) {
		return
	}
	sv, err := s.Svc.AnswerSurvey(r.Context(), c, id, in.Rating, in.Comment)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.json(w, http.StatusOK, toSurvey(sv))
}

type typingRequest struct {
	Typing bool `json:"typing"`
}

func (s *Server) typing(w http.ResponseWriter, r *http.Request) {
	c := s.caller(r)
	if !s.allow(w, r, PolicyCall, c.Token) {
		return
	}
	var in typingRequest
	if !s.decode(w, r, &in) {
		return
	}
	if err := s.Svc.SetTyping(r.Context(), c, in.Typing); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) resolve(w http.ResponseWriter, r *http.Request) {
	c := s.caller(r)
	if !s.allow(w, r, PolicyCall, c.Token) {
		return
	}
	conv, err := s.Svc.EndConversation(r.Context(), c)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.json(w, http.StatusOK, toConversation(conv))
}

func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	c := s.caller(r)
	if !s.allow(w, r, PolicyCall, c.Token) {
		return
	}
	if err := s.Svc.Revoke(r.Context(), c); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// allow spends a rate limit event; an empty value (no token) spends under the client IP.
func (s *Server) allow(w http.ResponseWriter, r *http.Request, policy, value string) bool {
	if s.Limiter == nil {
		return true
	}
	if value == "" {
		value = "ip:" + httpx.ClientIP(r, s.TrustedProxies).String()
	}
	ok, retry := s.Limiter.Allow(r.Context(), policy, value)
	if !ok {
		rejected(r.Context(), "limit")
		s.fail(w, r, httpx.RateLimited(retry))
	}
	return ok
}

func (s *Server) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		s.fail(w, r, httpx.BadRequest("The body is not valid JSON for this call."))
		return false
	}
	return true
}

func (s *Server) json(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.WriteError(w, r, s.Logger, ToHTTP(err))
}

// Error codes of the public API (spec 0028 §7). The widget translates them.
const (
	CodeUnauthorized     = "session_invalid"
	CodeIdentity         = "identity_required"
	CodeOrigin           = "origin_not_allowed"
	CodeDisabled         = "widget_disabled"
	CodeNotFound         = "conversation_not_found"
	CodeEndDisabled      = "end_disabled"
	CodeResolved         = "conversation_resolved"
	CodeVersionConflict  = "version_conflict"
	CodeAttachmentsOff   = "attachments_disabled"
	CodeNotAvailable     = "attachment_not_available"
	CodeSurveyClosed     = "survey_closed"
	detailSessionInvalid = "The widget key or the visitor session is not valid. Open a new session."
)

// ToHTTP turns the errors of the widget into problems.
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
	case errors.Is(err, domain.ErrBadKey):
		return httpx.NewError(http.StatusUnauthorized, CodeUnauthorized, detailSessionInvalid)
	case errors.Is(err, domain.ErrIdentityRequired):
		return httpx.NewError(http.StatusUnauthorized, CodeIdentity, "This site requires a verified user.")
	case errors.Is(err, domain.ErrOriginNotAllowed):
		return httpx.NewError(http.StatusForbidden, CodeOrigin, "The widget is not allowed on this site.")
	case errors.Is(err, domain.ErrDisabled):
		return httpx.NewError(http.StatusForbidden, CodeDisabled, "The widget is turned off.")
	case errors.Is(err, domain.ErrEndDisabled):
		return httpx.NewError(http.StatusForbidden, CodeEndDisabled, "Ending the conversation is turned off.")
	case errors.Is(err, domain.ErrNotFound):
		return httpx.NewError(http.StatusNotFound, CodeNotFound, "")
	case errors.Is(err, domain.ErrConversationResolved):
		return httpx.NewError(http.StatusConflict, CodeResolved, "")
	case errors.Is(err, domain.ErrAttachmentsDisabled):
		return httpx.NewError(http.StatusForbidden, CodeAttachmentsOff, "This widget does not take files.")
	case errors.Is(err, domain.ErrAttachmentNotAvailable):
		return httpx.NewError(http.StatusConflict, CodeNotAvailable, "A file of the message is not an upload of yours ready to send.")
	case errors.Is(err, domain.ErrSurveyClosed):
		return httpx.NewError(http.StatusConflict, CodeSurveyClosed, "The survey no longer takes answers.")
	case errors.Is(err, domain.ErrVersionConflict):
		return httpx.NewError(http.StatusConflict, CodeVersionConflict, "The settings changed since you read them.")
	}
	return err
}
