// Package meta holds the Messenger and Instagram channels (spec 0051): the providers that
// connect a Facebook page or an Instagram professional account with its Meta app, the
// adapter that verifies and parses Meta's webhooks, and the client that sends messages,
// reads profiles and renews Instagram tokens. Only bootstrap imports it (ADR-0007), and
// only with MESSENGER_ENABLED or INSTAGRAM_ENABLED.
package meta

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// Provider keys.
const (
	Messenger = "messenger"
	Instagram = "instagram"
)

// Field keys. AccountID is the page id (Messenger) or the Instagram account id.
const (
	FieldPageID      = "page_id"
	FieldAccountID   = "account_id"
	FieldAccessToken = "access_token"
	FieldAppSecret   = "app_secret"
	// Filled from Meta when the connection is verified, shown on the connection tab.
	ConfigPageName = "page_name"
	ConfigUsername = "username"
	// CredRefreshedAt is when omni last renewed an Instagram token (Unix seconds), kept
	// with the token. Omni writes it; it is never typed.
	CredRefreshedAt = "refreshed_at"
)

// RefreshEvery is how often omni renews an Instagram token, well inside its 60 days.
const RefreshEvery = 7 * 24 * time.Hour

// Renewer stores renewed credentials of a connection when the stored ones are still
// those that were renewed (integrations.Module.RenewCredentials).
type Renewer interface {
	RenewCredentials(ctx context.Context, id uuid.UUID, keep func(stored map[string]string) bool, next map[string]string) (map[string]string, error)
}

// RejectMissingPermission is the coded rejection of a token that cannot subscribe the app.
const RejectMissingPermission = "credentials_missing_permission"

var (
	numericID = regexp.MustCompile(`^[0-9]{5,32}$`)
	appSecret = regexp.MustCompile(`^[A-Za-z0-9]{16,128}$`)
)

// ReplyWindow is Meta's standard messaging window: free messages only within 24 hours of
// the contact's last message.
const ReplyWindow = 24 * time.Hour

// Text limits: Instagram counts bytes; Messenger publishes no maximum, so omni keeps to
// the 2000 characters Meta's own clients take.
const (
	MaxMessengerText = 2000
	MaxInstagramText = 1000
)

// Webhook fields omni subscribes the app to, per channel.
var (
	// feed and comments bring the public comments of the posts (spec 0061); omni keeps them
	// only for inboxes that take them.
	messengerFields = []string{"messages", "message_echoes", "message_deliveries", "message_reads", "message_reactions", "messaging_postbacks", "feed"}
	instagramFields = []string{"messages", "message_reactions", "messaging_seen", "messaging_postbacks", "comments"}
)

// Provider is Messenger or Instagram as an integrations.Provider.
type Provider struct {
	// Channel is Messenger or Instagram.
	Channel string
	Client  *Client
	// Renew stores a renewed Instagram token (spec 0051 §4); nil never renews.
	Renew Renewer
	// Now is the clock of the renewals (nil: time.Now).
	Now func() time.Time
}

var (
	_ integrations.Provider      = Provider{}
	_ integrations.Describer     = Provider{}
	_ integrations.Capable       = Provider{}
	_ integrations.HealthChecker = Provider{}
)

// Key implements integrations.Provider.
func (p Provider) Key() string { return p.Channel }

func (p Provider) idField() string {
	if p.Channel == Instagram {
		return FieldAccountID
	}
	return FieldPageID
}

// Capabilities implements integrations.Capable.
func (p Provider) Capabilities() integrations.Capabilities {
	c := integrations.Capabilities{ReplyWindow: ReplyWindow, WebhookVerification: true, MaxTextLength: MaxMessengerText,
		FileFits: MessengerFileFits, MaxDownloadBytes: MaxDownloadBytes, HumanAgentWindow: HumanAgentWindow,
		Comments: true, Options: true}
	if p.Channel == Instagram {
		// Instagram takes files only by a public link, which omni does not give yet. Its
		// contacts see the company's reactions; Messenger's Send API has none (§5.5).
		c.MaxTextLength, c.FileFits, c.Reactions = MaxInstagramText, noFiles, true
	}
	return c
}

// HumanAgentWindow is how long after the contact's last message a person may answer with
// Meta's HUMAN_AGENT tag, when the inbox turns it on (spec 0051 §5.2).
const HumanAgentWindow = 7 * 24 * time.Hour

// Fields implements integrations.Provider.
func (p Provider) Fields() []integrations.Field {
	return []integrations.Field{
		{Key: p.idField(), Kind: integrations.KindConfig, Required: true},
		{Key: FieldAccessToken, Kind: integrations.KindSecret, Required: true},
		{Key: FieldAppSecret, Kind: integrations.KindSecret, Required: true},
	}
}

// Normalize implements integrations.Provider: the id is digits, the token has no spaces,
// the App Secret is the alphanumeric value Meta shows. The id is the account id.
func (p Provider) Normalize(config, credentials map[string]string) (integrations.Account, error) {
	var bad []integrations.FieldError
	id := strings.TrimSpace(config[p.idField()])
	if !numericID.MatchString(id) {
		bad = append(bad, integrations.FieldError{Field: "config." + p.idField(), Code: "invalid"})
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
		ExternalID:  id,
		Config:      map[string]string{p.idField(): id},
		Credentials: map[string]string{FieldAccessToken: token, FieldAppSecret: secret},
	}, nil
}

// Verify implements integrations.Provider (Describe does the same and more).
func (p Provider) Verify(ctx context.Context, a integrations.Account) error {
	_, err := p.Describe(ctx, a)
	return err
}

type pageInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type igInfo struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Name     string `json:"name"`
}

type success struct {
	Success bool `json:"success"`
}

// Describe implements integrations.Describer (spec 0051 §4), outside any transaction: the
// token is of that page or account, and it can subscribe the app to its messages. It
// returns what to show of the account (page name or username).
func (p Provider) Describe(ctx context.Context, a integrations.Account) (map[string]string, error) {
	token, id := a.Credentials[FieldAccessToken], a.ExternalID
	out := map[string]string{}
	var sub success
	if p.Channel == Instagram {
		var me igInfo
		if err := p.Client.call(ctx, p.Client.InstagramURL, http.MethodGet, "me", token,
			url.Values{"fields": {"user_id,username,name"}}, nil, &me); err != nil {
			return nil, verifyError(err, "")
		}
		if me.UserID != id {
			return nil, integrations.ErrRejected // a token of another account
		}
		if err := p.Client.call(ctx, p.Client.InstagramURL, http.MethodPost, "me/subscribed_apps", token,
			url.Values{"subscribed_fields": {strings.Join(instagramFields, ",")}}, nil, &sub); err != nil || !sub.Success {
			return nil, subscribeError(err)
		}
		if v := clip(me.Username, 64); v != "" {
			out[ConfigUsername] = v
		}
		if v := clip(me.Name, 200); v != "" {
			out[ConfigPageName] = v
		}
		return out, nil
	}
	var page pageInfo
	if err := p.Client.call(ctx, p.Client.FacebookURL, http.MethodGet, url.PathEscape(id), token,
		url.Values{"fields": {"id,name"}}, nil, &page); err != nil {
		return nil, verifyError(err, "")
	}
	if page.ID != id {
		return nil, integrations.ErrRejected
	}
	if err := p.Client.call(ctx, p.Client.FacebookURL, http.MethodPost, url.PathEscape(id)+"/subscribed_apps", token,
		url.Values{"subscribed_fields": {strings.Join(messengerFields, ",")}}, nil, &sub); err != nil || !sub.Success {
		return nil, subscribeError(err)
	}
	if v := clip(page.Name, 200); v != "" {
		out[ConfigPageName] = v
	}
	return out, nil
}

func subscribeError(err error) error {
	if err == nil { // 2xx without success: Meta did not subscribe it
		return &integrations.RejectedError{Code: RejectMissingPermission}
	}
	return verifyError(err, RejectMissingPermission)
}

// CheckHealth implements integrations.HealthChecker (spec 0023): the token still reads the
// page or account. A token Meta no longer accepts (190) is ErrRejected. The webhook is set
// in Meta's app, so it is never reported as moved.
func (p Provider) CheckHealth(ctx context.Context, a integrations.Account, _ string) (integrations.HealthReport, error) {
	token := a.Credentials[FieldAccessToken]
	var err error
	if p.Channel == Instagram {
		var me igInfo
		err = p.Client.call(ctx, p.Client.InstagramURL, http.MethodGet, "me", token, url.Values{"fields": {"user_id"}}, nil, &me)
	} else {
		var page pageInfo
		err = p.Client.call(ctx, p.Client.FacebookURL, http.MethodGet, url.PathEscape(a.ExternalID), token,
			url.Values{"fields": {"id"}}, nil, &page)
	}
	if err != nil {
		return integrations.HealthReport{}, verifyError(err, "")
	}
	if p.Channel == Instagram {
		if err := p.renew(ctx, a); err != nil {
			return integrations.HealthReport{}, err
		}
	}
	return integrations.HealthReport{Details: map[string]string{}}, nil
}

// renew keeps an Instagram token alive (spec 0051 §4): a token omni has not seen renewed
// gets today as its date (Meta refuses to renew one younger than a day), and one renewed
// more than RefreshEvery ago is renewed. Only a token Meta no longer takes fails the check.
func (p Provider) renew(ctx context.Context, a integrations.Account) error {
	if p.Renew == nil || a.ConnectionID == uuid.Nil {
		return nil
	}
	now := time.Now()
	if p.Now != nil {
		now = p.Now()
	}
	old := a.Credentials[FieldAccessToken]
	next := maps.Clone(a.Credentials)
	last, err := strconv.ParseInt(a.Credentials[CredRefreshedAt], 10, 64)
	switch {
	case err != nil || last <= 0:
		next[CredRefreshedAt] = strconv.FormatInt(now.Unix(), 10)
	case now.Sub(time.Unix(last, 0)) < RefreshEvery:
		return nil
	default:
		r, err := p.Client.RefreshInstagramToken(ctx, old, now)
		switch {
		case errors.Is(err, integrations.ErrRejected):
			return err
		case err != nil:
			refreshes(ctx, "failed")
			return nil // tried again at the next check
		}
		next[FieldAccessToken] = r.Token
		next[CredRefreshedAt] = strconv.FormatInt(now.Unix(), 10)
	}
	if _, err := p.Renew.RenewCredentials(ctx, a.ConnectionID, func(stored map[string]string) bool {
		return stored[FieldAccessToken] == old
	}, next); err != nil {
		return err
	}
	if next[FieldAccessToken] != old {
		refreshes(ctx, "renewed")
	}
	return nil
}

// Refreshed is an Instagram token Meta renewed.
type Refreshed struct {
	Token     string
	ExpiresAt time.Time
}

// RefreshInstagramToken renews a long-lived Instagram token (60 days more). Meta refuses
// a token younger than 24 hours or one that expired: a refusal is ErrRejected.
func (c *Client) RefreshInstagramToken(ctx context.Context, token string, now time.Time) (Refreshed, error) {
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	// The refresh endpoint has no version in its path.
	u := c.InstagramURL + "/refresh_access_token"
	q := url.Values{"grant_type": {"ig_refresh_token"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u+"?"+q.Encode(), nil)
	if err != nil {
		return Refreshed{}, integrations.ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if err := c.do(req, &out); err != nil {
		return Refreshed{}, verifyError(err, "")
	}
	if len(out.AccessToken) < 20 || strings.ContainsAny(out.AccessToken, " \t\r\n") {
		return Refreshed{}, integrations.ErrUnavailable
	}
	r := Refreshed{Token: out.AccessToken}
	if out.ExpiresIn > 0 {
		r.ExpiresAt = now.Add(time.Duration(out.ExpiresIn) * time.Second).UTC()
	}
	return r, nil
}

// verifyError cuts a failure down to the integrations errors. A permission or "no such
// object" answer becomes the specific rejection, when there is one.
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
	if specific != "" && (ge.Code == 10 || ge.Code == 200 || ge.Code == 100 || ge.Status == http.StatusForbidden) {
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
