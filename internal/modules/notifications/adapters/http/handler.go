package http

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/notifications/app"
	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body (a push subscription is the biggest).
const MaxBodyBytes = 8 << 10

// UseCases are the use cases as the handler needs them (*app.Service). Each one checks the
// signed-in member itself.
type UseCases interface {
	List(ctx context.Context, unreadOnly bool, after *app.Cursor) (app.Page, error)
	CountUnread(ctx context.Context) (int, error)
	MarkRead(ctx context.Context, id uuid.UUID) error
	MarkUnread(ctx context.Context, id uuid.UUID) error
	ReadAll(ctx context.Context) error
	Preferences(ctx context.Context) (app.PreferencesView, error)
	PutPreferences(ctx context.Context, v app.PreferencesView) (app.PreferencesView, error)
	PushPublicKey(ctx context.Context) (string, error)
	Subscribe(ctx context.Context, sub domain.Subscription, userAgent string) error
	Unsubscribe(ctx context.Context, endpoint string) error

	// Reminders (spec 0052).
	ConversationReminders(ctx context.Context, conversation uuid.UUID) ([]domain.Reminder, error)
	CreateReminder(ctx context.Context, conversation uuid.UUID, in app.ReminderInput) (domain.Reminder, error)
	UpdateReminder(ctx context.Context, id uuid.UUID, ch app.ReminderChange) (domain.Reminder, error)
	DeleteReminder(ctx context.Context, id uuid.UUID) error
	MyReminders(ctx context.Context, status domain.ReminderStatus, after *app.Cursor) (app.ReminderPage, error)
}

// Server implements the generated StrictServerInterface for the notifications tag.
type Server struct{ uc UseCases }

// NewServer returns the notifications HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

type userAgentKey struct{}

// Middleware limits bodies and keeps the user agent for the list of a person's browsers.
func Middleware(next http.Handler) http.Handler {
	return http.MaxBytesHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), userAgentKey{}, r.UserAgent())
		next.ServeHTTP(w, r.WithContext(ctx))
	}), MaxBodyBytes)
}

func userAgent(ctx context.Context) string {
	ua, _ := ctx.Value(userAgentKey{}).(string)
	return ua
}

// ToHTTP translates the domain errors of the use cases (spec 0030 §7). An *httpx.Error
// passes as it is; anything else is a 503.
func ToHTTP(err error) error {
	var he *httpx.Error
	if errors.As(err, &he) {
		return he
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrInvalidPreferences, http.StatusUnprocessableEntity, "invalid_preferences", "Every reason must be given once, with a known sound mode."},
		{domain.ErrInvalidEndpoint, http.StatusUnprocessableEntity, "invalid_push_endpoint", "The push endpoint or its keys are not accepted."},
		{domain.ErrPushNotConfigured, http.StatusConflict, "push_not_configured", "This server has no keys for browser pushes."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

// encodeCursor and decodeCursor keep the position of a page opaque to the client.
func encodeCursor(c *app.Cursor) *string {
	if c == nil {
		return nil
	}
	s := base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.At.UnixNano(), 10) + "." + c.ID.String()))
	return &s
}

func decodeCursor(s string) (*app.Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	at, id, ok := strings.Cut(string(b), ".")
	if !ok {
		return nil, errors.New("no separator")
	}
	ns, err := strconv.ParseInt(at, 10, 64)
	if err != nil {
		return nil, err
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	return &app.Cursor{At: time.Unix(0, ns).UTC(), ID: u}, nil
}

// ListNotifications implements StrictServerInterface.
func (s *Server) ListNotifications(ctx context.Context, req ListNotificationsRequestObject) (ListNotificationsResponseObject, error) {
	var after *app.Cursor
	if req.Params.Cursor != nil && *req.Params.Cursor != "" {
		c, err := decodeCursor(*req.Params.Cursor)
		if err != nil {
			return nil, httpx.BadRequest("The cursor is not valid.")
		}
		after = c
	}
	unread := req.Params.Status != nil && *req.Params.Status == ListNotificationsParamsStatusUnread
	p, err := s.uc.List(ctx, unread, after)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListNotifications200JSONResponse{Items: make([]Notification, len(p.Items)), NextCursor: encodeCursor(p.Next)}
	for i, it := range p.Items {
		out.Items[i] = Notification{
			Id: it.ID, ConversationId: it.ConversationID, ConversationNumber: it.ConversationNumber, InboxId: it.InboxID,
			ContactId: it.ContactID, Reason: NotificationReason(it.Reason), Count: it.Count, Read: it.Read(),
			Actor: NotificationActor{Type: NotificationActorType(it.ActorType), Id: it.ActorID}, LastActivityAt: it.LastActivityAt,
		}
	}
	return out, nil
}

// CountUnreadNotifications implements StrictServerInterface.
func (s *Server) CountUnreadNotifications(ctx context.Context, _ CountUnreadNotificationsRequestObject) (CountUnreadNotificationsResponseObject, error) {
	n, err := s.uc.CountUnread(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CountUnreadNotifications200JSONResponse{Count: int32(n)}, nil //nolint:gosec // capped at domain.MaxCount
}

// MarkNotificationRead implements StrictServerInterface.
func (s *Server) MarkNotificationRead(ctx context.Context, req MarkNotificationReadRequestObject) (MarkNotificationReadResponseObject, error) {
	if err := s.uc.MarkRead(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return MarkNotificationRead204Response{}, nil
}

// MarkNotificationUnread implements StrictServerInterface.
func (s *Server) MarkNotificationUnread(ctx context.Context, req MarkNotificationUnreadRequestObject) (MarkNotificationUnreadResponseObject, error) {
	if err := s.uc.MarkUnread(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return MarkNotificationUnread204Response{}, nil
}

// MarkAllNotificationsRead implements StrictServerInterface.
func (s *Server) MarkAllNotificationsRead(ctx context.Context, _ MarkAllNotificationsReadRequestObject) (MarkAllNotificationsReadResponseObject, error) {
	if err := s.uc.ReadAll(ctx); err != nil {
		return nil, ToHTTP(err)
	}
	return MarkAllNotificationsRead204Response{}, nil
}

func toPreferences(v app.PreferencesView) NotificationPreferences {
	media := func(r domain.Reason) NotificationMedia {
		m := v.Types[r]
		return NotificationMedia{InApp: m.InApp, Email: m.Email, Push: m.Push}
	}
	var out NotificationPreferences
	out.Types.Assigned = media(domain.ReasonAssigned)
	out.Types.NewMessage = media(domain.ReasonNewMessage)
	out.Types.NewConversation = media(domain.ReasonNewConversation)
	out.Types.Mention = media(domain.ReasonMention)
	out.Types.SlaMissed = media(domain.ReasonSLAMissed)
	out.Types.Reminder = media(domain.ReasonReminder)
	out.Types.OrderPaid = media(domain.ReasonOrderPaid)
	out.Sound.Mode = NotificationPreferencesSoundMode(v.Settings.SoundMode)
	out.Sound.Always = v.Settings.SoundAlways
	return out
}

func fromPreferences(p NotificationPreferences) app.PreferencesView {
	media := func(m NotificationMedia) domain.Media {
		return domain.Media{InApp: m.InApp, Email: m.Email, Push: m.Push}
	}
	return app.PreferencesView{
		Types: domain.Preferences{
			domain.ReasonAssigned:        media(p.Types.Assigned),
			domain.ReasonNewMessage:      media(p.Types.NewMessage),
			domain.ReasonNewConversation: media(p.Types.NewConversation),
			domain.ReasonMention:         media(p.Types.Mention),
			domain.ReasonSLAMissed:       media(p.Types.SlaMissed),
			domain.ReasonReminder:        media(p.Types.Reminder),
			domain.ReasonOrderPaid:       media(p.Types.OrderPaid),
		},
		Settings: domain.Settings{SoundMode: string(p.Sound.Mode), SoundAlways: p.Sound.Always},
	}
}

// GetNotificationPreferences implements StrictServerInterface.
func (s *Server) GetNotificationPreferences(ctx context.Context, _ GetNotificationPreferencesRequestObject) (GetNotificationPreferencesResponseObject, error) {
	v, err := s.uc.Preferences(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetNotificationPreferences200JSONResponse(toPreferences(v)), nil
}

// PutNotificationPreferences implements StrictServerInterface.
func (s *Server) PutNotificationPreferences(ctx context.Context, req PutNotificationPreferencesRequestObject) (PutNotificationPreferencesResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	v, err := s.uc.PutPreferences(ctx, fromPreferences(*req.Body))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PutNotificationPreferences200JSONResponse(toPreferences(v)), nil
}

// GetPushConfig implements StrictServerInterface.
func (s *Server) GetPushConfig(ctx context.Context, _ GetPushConfigRequestObject) (GetPushConfigResponseObject, error) {
	key, err := s.uc.PushPublicKey(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := GetPushConfig200JSONResponse{}
	if key != "" {
		out.PublicKey = &key
	}
	return out, nil
}

// SubscribePush implements StrictServerInterface.
func (s *Server) SubscribePush(ctx context.Context, req SubscribePushRequestObject) (SubscribePushResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	sub := domain.Subscription{Endpoint: req.Body.Endpoint, P256DH: req.Body.Keys.P256dh, Auth: req.Body.Keys.Auth}
	if err := s.uc.Subscribe(ctx, sub, userAgent(ctx)); err != nil {
		return nil, ToHTTP(err)
	}
	return SubscribePush204Response{}, nil
}

// UnsubscribePush implements StrictServerInterface.
func (s *Server) UnsubscribePush(ctx context.Context, req UnsubscribePushRequestObject) (UnsubscribePushResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	if err := s.uc.Unsubscribe(ctx, req.Body.Endpoint); err != nil {
		return nil, ToHTTP(err)
	}
	return UnsubscribePush204Response{}, nil
}
