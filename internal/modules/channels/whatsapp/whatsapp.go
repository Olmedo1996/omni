// Package whatsapp is the WhatsApp Cloud API channel (spec 0020): the provider that
// connects a Meta app and phone number, the adapter that verifies and parses Meta's
// webhooks, and the Graph client that sends messages and reads templates. Only bootstrap
// imports it (ADR-0007), and only with WHATSAPP_ENABLED.
package whatsapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// Key is the provider key.
const Key = "whatsapp"

// Field keys.
const (
	FieldPhoneNumberID     = "phone_number_id"
	FieldBusinessAccountID = "business_account_id"
	FieldAccessToken       = "access_token"
	FieldAppSecret         = "app_secret"
	// Filled from Meta when the connection is verified, shown on the connection tab.
	ConfigDisplayPhone = "display_phone_number"
	ConfigVerifiedName = "verified_name"
)

// Codes of the specific rejections at connection time (spec 0020 §4).
const (
	RejectPhoneNotInAccount  = "phone_not_in_business_account"
	RejectMissingPermission  = "credentials_missing_permission"
	maxPhoneNumbersPages     = 10
	metaPermissionCode       = 10
	metaPermissionDenied     = 200
	metaObjectMissingOrNoACL = 100
)

var (
	numericID = regexp.MustCompile(`^[0-9]{5,32}$`)
	appSecret = regexp.MustCompile(`^[A-Za-z0-9]{16,128}$`)
)

// Provider is WhatsApp as an integrations.Provider.
type Provider struct{ Graph *Client }

var (
	_ integrations.Provider      = Provider{}
	_ integrations.Describer     = Provider{}
	_ integrations.Capable       = Provider{}
	_ integrations.HealthChecker = Provider{}
)

// Key implements integrations.Provider.
func (Provider) Key() string { return Key }

// ReplyWindow is Meta's customer service window: free text only within 24 hours of the
// contact's last message.
const ReplyWindow = 24 * time.Hour

// ReactionMaxAge is how old a message can be for Meta to deliver a reaction to it.
const ReactionMaxAge = 30 * 24 * time.Hour

// Capabilities implements integrations.Capable.
func (Provider) Capabilities() integrations.Capabilities {
	return integrations.Capabilities{
		ReplyWindow: ReplyWindow, Templates: true, WebhookVerification: true, MaxTextLength: MaxTextLen, FileFits: Fits,
		Reactions: true, ReactionMaxAge: ReactionMaxAge, Quote: true, Options: true,
	}
}

// Fields implements integrations.Provider.
func (Provider) Fields() []integrations.Field {
	return []integrations.Field{
		{Key: FieldPhoneNumberID, Kind: integrations.KindConfig, Required: true},
		{Key: FieldBusinessAccountID, Kind: integrations.KindConfig, Required: true},
		{Key: FieldAccessToken, Kind: integrations.KindSecret, Required: true},
		{Key: FieldAppSecret, Kind: integrations.KindSecret, Required: true},
	}
}

// Normalize implements integrations.Provider: ids are digits, the token has no spaces, the
// App Secret is the alphanumeric value Meta shows. The phone_number_id is the account id.
func (Provider) Normalize(config, credentials map[string]string) (integrations.Account, error) {
	var bad []integrations.FieldError
	phone := strings.TrimSpace(config[FieldPhoneNumberID])
	if !numericID.MatchString(phone) {
		bad = append(bad, integrations.FieldError{Field: "config." + FieldPhoneNumberID, Code: "invalid"})
	}
	waba := strings.TrimSpace(config[FieldBusinessAccountID])
	if !numericID.MatchString(waba) {
		bad = append(bad, integrations.FieldError{Field: "config." + FieldBusinessAccountID, Code: "invalid"})
	}
	token := strings.TrimSpace(credentials[FieldAccessToken])
	if len(token) < 20 || strings.ContainsAny(token, " \t\r\n") {
		bad = append(bad, integrations.FieldError{Field: "credentials." + FieldAccessToken, Code: "invalid"})
	}
	secret := strings.TrimSpace(credentials[FieldAppSecret])
	if !appSecret.MatchString(secret) {
		bad = append(bad, integrations.FieldError{Field: "credentials." + FieldAppSecret, Code: "invalid"})
	}
	if len(bad) > 0 {
		return integrations.Account{}, &integrations.ValidationError{Fields: bad}
	}
	return integrations.Account{
		ExternalID:  phone,
		Config:      map[string]string{FieldPhoneNumberID: phone, FieldBusinessAccountID: waba},
		Credentials: map[string]string{FieldAccessToken: token, FieldAppSecret: secret},
	}, nil
}

// Verify implements integrations.Provider (Describe does the same and more).
func (p Provider) Verify(ctx context.Context, a integrations.Account) error {
	_, err := p.Describe(ctx, a)
	return err
}

type phoneInfo struct {
	ID                 string `json:"id"`
	DisplayPhoneNumber string `json:"display_phone_number"`
	VerifiedName       string `json:"verified_name"`
}

type page[T any] struct {
	Data   []T `json:"data"`
	Paging struct {
		Cursors struct {
			After string `json:"after"`
		} `json:"cursors"`
		Next string `json:"next"`
	} `json:"paging"`
}

// Describe implements integrations.Describer. It makes the three checks of spec 0020 §4,
// outside any transaction: the token can read the number, the number belongs to the
// WhatsApp Business Account, and the token can read its templates. It returns what to
// show of the number (display number and verified name).
func (p Provider) Describe(ctx context.Context, a integrations.Account) (map[string]string, error) {
	token := a.Credentials[FieldAccessToken]
	phone, waba := a.Config[FieldPhoneNumberID], a.Config[FieldBusinessAccountID]

	var info phoneInfo
	q := url.Values{"fields": {"display_phone_number,verified_name,quality_rating"}}
	if err := p.Graph.call(ctx, http.MethodGet, url.PathEscape(phone), token, q, nil, &info); err != nil {
		return nil, verifyError(err, "")
	}

	found := false
	after := ""
	for i := 0; i < maxPhoneNumbersPages && !found; i++ {
		var pg page[phoneInfo]
		q := url.Values{"fields": {"id"}, "limit": {"100"}}
		if after != "" {
			q.Set("after", after)
		}
		if err := p.Graph.call(ctx, http.MethodGet, url.PathEscape(waba)+"/phone_numbers", token, q, nil, &pg); err != nil {
			return nil, verifyError(err, RejectPhoneNotInAccount)
		}
		for _, n := range pg.Data {
			if n.ID == phone {
				found = true
				break
			}
		}
		after = pg.Paging.Cursors.After
		if pg.Paging.Next == "" || after == "" {
			break
		}
	}
	if !found {
		return nil, &integrations.RejectedError{Code: RejectPhoneNotInAccount}
	}

	var tpl page[struct{}]
	q = url.Values{"fields": {"name"}, "limit": {"1"}}
	if err := p.Graph.call(ctx, http.MethodGet, url.PathEscape(waba)+"/message_templates", token, q, nil, &tpl); err != nil {
		return nil, verifyError(err, RejectMissingPermission)
	}

	out := map[string]string{}
	if v := clip(info.DisplayPhoneNumber, 64); v != "" {
		out[ConfigDisplayPhone] = v
	}
	if v := clip(info.VerifiedName, 200); v != "" {
		out[ConfigVerifiedName] = v
	}
	return out, nil
}

// Detail keys of a health report (spec 0023 §5.2): Meta's own values, shown as they are.
const (
	DetailStatus         = "status"
	DetailQuality        = "quality_rating"
	DetailNameStatus     = "name_status"
	DetailMessagingLimit = "messaging_limit_tier"
)

// Meta's statuses of a number that stop it from working (blocked, restricted, disconnected
// or deleted), and those that mean its quality dropped.
var (
	restrictedStatus = map[string]bool{"BANNED": true, "RESTRICTED": true, "DISCONNECTED": true, "DELETED": true}
	flaggedStatus    = map[string]bool{"FLAGGED": true, "RATE_LIMITED": true}
	lowQuality       = map[string]bool{"YELLOW": true, "RED": true}
)

type phoneHealth struct {
	Status         string `json:"status"`
	QualityRating  string `json:"quality_rating"`
	NameStatus     string `json:"name_status"`
	MessagingLimit string `json:"messaging_limit_tier"`
}

type debugToken struct {
	Data struct {
		IsValid   bool  `json:"is_valid"`
		ExpiresAt int64 `json:"expires_at"`
	} `json:"data"`
}

// CheckHealth implements integrations.HealthChecker (spec 0023 §5.2): the number's status,
// quality, name status and messaging limit, and, when Graph answers debug_token for the
// token itself, when the token expires. A token Meta no longer accepts (190) is
// ErrRejected. WhatsApp's webhook is set in Meta's app, so it is never reported as moved.
func (p Provider) CheckHealth(ctx context.Context, a integrations.Account, _ string) (integrations.HealthReport, error) {
	token := a.Credentials[FieldAccessToken]
	var ph phoneHealth
	q := url.Values{"fields": {"status,quality_rating,name_status,messaging_limit_tier"}}
	if err := p.Graph.call(ctx, http.MethodGet, url.PathEscape(a.Config[FieldPhoneNumberID]), token, q, nil, &ph); err != nil {
		return integrations.HealthReport{}, verifyError(err, "")
	}
	status, quality := strings.ToUpper(ph.Status), strings.ToUpper(ph.QualityRating)
	r := integrations.HealthReport{
		Restricted: restrictedStatus[status],
		QualityLow: lowQuality[quality] || flaggedStatus[status],
		Details:    map[string]string{},
	}
	for k, v := range map[string]string{DetailStatus: ph.Status, DetailQuality: ph.QualityRating,
		DetailNameStatus: ph.NameStatus, DetailMessagingLimit: ph.MessagingLimit} {
		if v = clip(v, 32); v != "" {
			r.Details[k] = v
		}
	}
	// Best effort: a token that cannot inspect itself is not a problem of the account.
	var dt debugToken
	if err := p.Graph.call(ctx, http.MethodGet, "debug_token", token, url.Values{"input_token": {token}}, nil, &dt); err == nil &&
		dt.Data.IsValid && dt.Data.ExpiresAt > 0 {
		at := time.Unix(dt.Data.ExpiresAt, 0).UTC()
		r.TokenExpiresAt = &at
	}
	return r, nil
}

// verifyError cuts a Graph failure down to the integrations errors. A permission or
// "no such object" answer becomes the specific rejection of the step, when it has one.
func verifyError(err error, specific string) error {
	ge, ok := AsError(err)
	if !ok {
		return integrations.ErrUnavailable
	}
	switch ge.Class {
	case ClassToken:
		return integrations.ErrRejected
	case ClassRetry, ClassUnknown:
		return integrations.ErrUnavailable
	}
	if specific != "" && (ge.Code == metaPermissionCode || ge.Code == metaPermissionDenied ||
		ge.Code == metaObjectMissingOrNoACL || ge.Status == http.StatusForbidden) {
		return &integrations.RejectedError{Code: specific}
	}
	if ge.Status >= 400 && ge.Status < 500 {
		return integrations.ErrRejected
	}
	return integrations.ErrUnavailable
}

// clip trims s and cuts it to at most n bytes without splitting a character.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

var _ integrations.TemplateSource = Provider{}

// Templates reads one page of the approved templates of the account (spec 0020 §5.3).
func (p Provider) Templates(ctx context.Context, a integrations.Account, cursor string) (integrations.TemplatePage, error) {
	page, err := p.Graph.Templates(ctx, a.Config[FieldBusinessAccountID], a.Credentials[FieldAccessToken], cursor)
	if errors.Is(err, ErrBadTemplate) {
		return integrations.TemplatePage{}, &integrations.ValidationError{Fields: []integrations.FieldError{{Field: "cursor", Code: "invalid"}}}
	}
	return page, templateError(err)
}

// Template finds the approved template with that name and language.
func (p Provider) Template(ctx context.Context, a integrations.Account, name, language string) (integrations.Template, error) {
	t, err := p.Graph.TemplateByName(ctx, a.Config[FieldBusinessAccountID], a.Credentials[FieldAccessToken], name, language)
	if errors.Is(err, ErrBadTemplate) {
		// A name or language Meta could never have approved.
		return integrations.Template{}, integrations.ErrTemplateNotFound
	}
	return t, templateError(err)
}

// templateError cuts a Graph failure while reading templates down to the integrations
// errors. Only a token failure says the credentials are bad; a missing permission or any
// other answer is "unavailable", so reading the catalogue never blocks sending.
func templateError(err error) error {
	if err == nil || errors.Is(err, integrations.ErrTemplateNotFound) {
		return err
	}
	if ge, ok := AsError(err); ok && ge.Class == ClassToken {
		return integrations.ErrRejected
	}
	return integrations.ErrUnavailable
}
