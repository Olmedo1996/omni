package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// PanelUseCases are the settings use cases as the panel handler needs them (*app.Service).
// Each one checks the admin permission itself.
type PanelUseCases interface {
	Settings(ctx context.Context, inbox uuid.UUID) (domain.Settings, error)
	SaveSettings(ctx context.Context, inbox uuid.UUID, st domain.Settings) (domain.Settings, error)
	Installation(ctx context.Context, inbox uuid.UUID) (string, domain.Secrets, error)
	RotateSecret(ctx context.Context, inbox uuid.UUID) (domain.Secrets, error)
}

// Panel implements the generated StrictServerInterface for the webchat tag.
type Panel struct {
	uc PanelUseCases
	// origin serves the widget (WIDGET_PUBLIC_URL); empty when the server has none.
	origin string
	now    func() time.Time
}

// NewPanel returns the panel HTTP server.
func NewPanel(uc PanelUseCases, origin string) *Panel {
	return &Panel{uc: uc, origin: origin, now: time.Now}
}

var _ StrictServerInterface = (*Panel)(nil)

// PanelBodyLimit rejects bodies over 64 KiB: fifty domains and a few texts.
func PanelBodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, 64<<10) }

// GetWebchatSettings implements GET /api/v1/inboxes/{id}/webchat.
func (p *Panel) GetWebchatSettings(ctx context.Context, req GetWebchatSettingsRequestObject) (GetWebchatSettingsResponseObject, error) {
	st, err := p.uc.Settings(ctx, req.Id)
	if err != nil {
		return nil, panelError(err)
	}
	return GetWebchatSettings200JSONResponse(toSettings(st)), nil
}

// UpdateWebchatSettings implements PUT /api/v1/inboxes/{id}/webchat.
func (p *Panel) UpdateWebchatSettings(ctx context.Context, req UpdateWebchatSettingsRequestObject) (UpdateWebchatSettingsResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	if req.Body.Version < 0 {
		return nil, httpx.Validation(httpx.FieldError{Field: "version", Code: "invalid"})
	}
	st, err := p.uc.SaveSettings(ctx, req.Id, fromSettings(*req.Body))
	if err != nil {
		return nil, panelError(err)
	}
	return UpdateWebchatSettings200JSONResponse(toSettings(st)), nil
}

// GetWebchatInstall implements GET /api/v1/inboxes/{id}/webchat/install.
func (p *Panel) GetWebchatInstall(ctx context.Context, req GetWebchatInstallRequestObject) (GetWebchatInstallResponseObject, error) {
	if p.origin == "" {
		return nil, notConfigured()
	}
	key, sec, err := p.uc.Installation(ctx, req.Id)
	if err != nil {
		return nil, panelError(err)
	}
	return GetWebchatInstall200JSONResponse(p.install(key, sec)), nil
}

// RotateWebchatSecret implements POST /api/v1/inboxes/{id}/webchat/hmac-secret/rotate.
func (p *Panel) RotateWebchatSecret(ctx context.Context, req RotateWebchatSecretRequestObject) (RotateWebchatSecretResponseObject, error) {
	if p.origin == "" {
		return nil, notConfigured()
	}
	if _, err := p.uc.RotateSecret(ctx, req.Id); err != nil {
		return nil, panelError(err)
	}
	// The installation is read again so the answer is the same as GET's.
	key, sec, err := p.uc.Installation(ctx, req.Id)
	if err != nil {
		return nil, panelError(err)
	}
	return RotateWebchatSecret200JSONResponse(p.install(key, sec)), nil
}

// panelError translates the errors of the settings use cases: a missing widget is a plain
// not_found here, and anything unknown a 503.
func panelError(err error) error {
	var he *httpx.Error
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return httpx.NewError(http.StatusNotFound, httpx.CodeNotFound, "")
	case errors.As(ToHTTP(err), &he):
		return he
	}
	return httpx.ServiceUnavailable(err)
}

func notConfigured() error {
	return httpx.NewError(http.StatusServiceUnavailable, "widget_not_configured",
		"The server has no WIDGET_PUBLIC_URL, so the widget cannot be installed.")
}

func (p *Panel) install(key string, sec domain.Secrets) WebchatInstall {
	out := WebchatInstall{Key: key, WidgetUrl: p.origin, Script: Snippet(p.origin, key), HmacSecret: sec.Current}
	if sec.Previous != "" && sec.PreviousUntil.After(p.now()) {
		until := sec.PreviousUntil.UTC()
		out.HmacPreviousUntil = &until
	}
	return out
}

// Snippet is the script a site pastes before the end of its body: it queues the calls to
// window.Omni until sdk.js loads and starts the widget with key.
func Snippet(origin, key string) string {
	o, _ := json.Marshal(origin)
	k, _ := json.Marshal(key)
	return "<script>\n" +
		"(function(w,d,u,k){var o=w.Omni=w.Omni||{q:[]};" +
		`["init","open","close","toggle","setUser","setLocale","reset","on"].forEach(function(m){o[m]=o[m]||function(){o.q.push([m,arguments])}});` +
		`var s=d.createElement("script");s.src=u+"/widget/sdk.js";s.async=true;d.head.appendChild(s);o.init({key:k})})` +
		"(window,document," + string(o) + "," + string(k) + ");\n" +
		"</script>"
}

func toSettings(s domain.Settings) WebchatSettings {
	domains := s.AllowedDomains
	if domains == nil {
		domains = []string{}
	}
	return WebchatSettings{
		Color: s.Color, WelcomeTitle: s.WelcomeTitle, WelcomeTagline: s.WelcomeTagline,
		ReplyTime: WebchatSettingsReplyTime(s.ReplyTime), Position: WebchatSettingsPosition(s.Position),
		Locale: WebchatSettingsLocale(s.Locale), PrechatEnabled: s.PrechatEnabled, PrechatMessage: s.PrechatMessage,
		PrechatName: WebchatFieldMode(s.PrechatName), PrechatEmail: WebchatFieldMode(s.PrechatEmail),
		PrechatPhone: WebchatFieldMode(s.PrechatPhone), EmailCollect: s.EmailCollect,
		EndConversation: s.EndConversation, AllowedDomains: domains, HmacRequired: s.HMACRequired,
		AllowAttachments: s.AllowAttachments, Version: s.Version,
	}
}

func fromSettings(w WebchatSettings) domain.Settings {
	return domain.Settings{
		Color: w.Color, WelcomeTitle: w.WelcomeTitle, WelcomeTagline: w.WelcomeTagline,
		ReplyTime: string(w.ReplyTime), Position: string(w.Position), Locale: string(w.Locale),
		PrechatEnabled: w.PrechatEnabled, PrechatMessage: w.PrechatMessage,
		PrechatName: domain.FieldMode(w.PrechatName), PrechatEmail: domain.FieldMode(w.PrechatEmail),
		PrechatPhone: domain.FieldMode(w.PrechatPhone), EmailCollect: w.EmailCollect,
		EndConversation: w.EndConversation, AllowedDomains: w.AllowedDomains, HMACRequired: w.HmacRequired,
		AllowAttachments: w.AllowAttachments, Version: w.Version,
	}
}
