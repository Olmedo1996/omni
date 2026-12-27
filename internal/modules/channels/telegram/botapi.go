package telegram

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// DefaultBaseURL is the Telegram Bot API.
const DefaultBaseURL = "https://api.telegram.org"

// maxResponseBytes bounds what is read of a Bot API answer.
const maxResponseBytes = 1 << 20

// Client calls the Bot API. The bot token is part of the URL path
// (/bot<token>/<method>), so the client never returns or logs a URL, a transport error,
// Telegram's description or a body: errors carry the class, the status and the code only.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	// Files moves file bodies (downloads and uploads), with a longer timeout than HTTP.
	// Nil uses HTTP.
	Files *http.Client
}

// NewClient returns a client with a bounded timeout. An empty baseURL is the real Bot API.
func NewClient(baseURL string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, Proxy: http.ProxyFromEnvironment}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 15 * time.Second, Transport: transport},
		Files:   &http.Client{Timeout: fileTimeout, Transport: transport},
	}
}

// Class says what to do with a failed call.
type Class string

// The classes of failure (spec 0021 §5.4).
const (
	// ClassRetry: Telegram did nothing (429, 5xx, network before the request was written).
	ClassRetry Class = "retry"
	// ClassPermanent: Telegram refused the request and will refuse it again.
	ClassPermanent Class = "permanent"
	// ClassToken: Telegram does not accept the bot token (revoked or wrong): 401 or 404.
	ClassToken Class = "token"
	// ClassUnknown: the request was written but no usable answer came; Telegram may have
	// acted on it.
	ClassUnknown Class = "unknown"
)

// Failure codes stored on a message that could not be sent (spec 0021 §5.4).
const (
	FailureCredentials  = "credentials_invalid"
	FailureBlocked      = "blocked"
	FailureChatNotFound = "chat_not_found"
	FailureBadRequest   = "bad_request"
	FailureRejected     = "rejected"
	// FailureTooBig: Telegram refuses a file over its limit (20 MB down, 50 MB up).
	FailureTooBig = "file_too_big"
	// FailureReactionInvalid: the chat does not take that emoji as a reaction (spec 0045).
	FailureReactionInvalid = "reaction_invalid"
	// Spec 0055. FailureNotModified: an edit to the text the message already has;
	// FailureMessageGone: Telegram no longer has the message; FailureCannotChange: the
	// message can no longer be edited or deleted (too old, or not the bot's).
	FailureNotModified  = "not_modified"
	FailureMessageGone  = "message_not_found"
	FailureCannotChange = "cannot_change"
)

// Error is a failed Bot API call.
type Error struct {
	Class  Class
	Status int
	// Code is the failure code of the message when Class is permanent or token.
	Code string
	// RetryAfter is Telegram's parameters.retry_after on a 429, 0 otherwise.
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	return fmt.Sprintf("telegram: bot api call failed: class=%s status=%d code=%s", e.Class, e.Status, e.Code)
}

// AsError returns the *Error inside err, if any.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

type envelope struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

// classify turns a failed answer into an Error. The description is only matched against
// fixed phrases; it never leaves this function.
func classify(status int, env envelope) *Error {
	code := env.ErrorCode
	if code == 0 {
		code = status
	}
	e := &Error{Status: status}
	switch {
	case code == http.StatusTooManyRequests:
		e.Class = ClassRetry
		if s := env.Parameters.RetryAfter; s > 0 && s < 3600 {
			e.RetryAfter = time.Duration(s) * time.Second
		}
	case code >= 500:
		e.Class = ClassRetry
	case code == http.StatusUnauthorized || code == http.StatusNotFound:
		e.Class, e.Code = ClassToken, FailureCredentials
	case code == http.StatusForbidden:
		e.Class, e.Code = ClassPermanent, FailureBlocked
	case code == http.StatusBadRequest:
		e.Class, e.Code = ClassPermanent, FailureBadRequest
		switch d := strings.ToLower(env.Description); {
		case strings.Contains(d, "chat not found"):
			e.Code = FailureChatNotFound
		case strings.Contains(d, "reaction_invalid"):
			e.Code = FailureReactionInvalid
		case strings.Contains(d, "message is not modified"):
			e.Code = FailureNotModified
		case strings.Contains(d, "message to edit not found"), strings.Contains(d, "message to delete not found"):
			e.Code = FailureMessageGone
		case strings.Contains(d, "message can't be edited"), strings.Contains(d, "message can't be deleted"):
			e.Code = FailureCannotChange
		}
	default:
		e.Class, e.Code = ClassPermanent, FailureRejected
	}
	return e
}

// call makes one POST to method with a JSON body. sideEffect says whether a request that
// reached Telegram without an answer may have done something (sendMessage): then the error
// is ClassUnknown instead of ClassRetry. out, when not nil, receives the result.
func (c *Client) call(ctx context.Context, token, method string, body, out any, sideEffect bool) error {
	b, err := json.Marshal(body)
	if err != nil {
		return &Error{Class: ClassPermanent, Code: FailureBadRequest}
	}
	return c.send(ctx, c.HTTP, token, method, "application/json", bytes.NewReader(b), out, sideEffect)
}

// send makes one POST to method with a body already encoded as contentType.
func (c *Client) send(ctx context.Context, hc *http.Client, token, method, contentType string, body io.Reader, out any, sideEffect bool) error {
	var written atomic.Bool // set by the transport's goroutine
	trace := &httptrace.ClientTrace{WroteRequest: func(httptrace.WroteRequestInfo) { written.Store(true) }}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodPost,
		c.BaseURL+"/bot"+token+"/"+method, body)
	if err != nil {
		return &Error{Class: ClassPermanent, Code: FailureBadRequest}
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := hc.Do(req) // err holds the URL, hence the token: dropped here
	if err != nil {
		if written.Load() && sideEffect {
			return &Error{Class: ClassUnknown}
		}
		return &Error{Class: ClassRetry}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	var env envelope
	if err == nil {
		err = json.Unmarshal(raw, &env)
	}
	if resp.StatusCode >= 300 {
		e := classify(resp.StatusCode, env)
		if e.Class == ClassPermanent && strings.Contains(strings.ToLower(env.Description), "file is too big") {
			e.Code = FailureTooBig
		}
		observeAPIError(ctx, e)
		return e
	}
	if err != nil || !env.OK {
		if sideEffect { // Telegram took it; we cannot tell what came of it
			return &Error{Class: ClassUnknown, Status: resp.StatusCode}
		}
		return &Error{Class: ClassRetry, Status: resp.StatusCode}
	}
	if out != nil {
		if err := json.Unmarshal(env.Result, out); err != nil {
			if sideEffect {
				return &Error{Class: ClassUnknown, Status: resp.StatusCode}
			}
			return &Error{Class: ClassRetry, Status: resp.StatusCode}
		}
	}
	return nil
}

// files returns the client that moves file bodies.
func (c *Client) files() *http.Client {
	if c.Files != nil {
		return c.Files
	}
	return c.HTTP
}

// User is the part of a Bot API User omni reads.
type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

// GetMe returns the bot of the token.
func (c *Client) GetMe(ctx context.Context, token string) (User, error) {
	var u User
	err := c.call(ctx, token, "getMe", struct{}{}, &u, false)
	return u, err
}

// AllowedUpdates are the updates omni asks Telegram for: messages and, since spec 0045,
// reactions, since spec 0055, edits, and since spec 0062 the taps on option buttons.
var AllowedUpdates = []string{"message", "edited_message", "message_reaction", "callback_query"}

// SetWebhook registers url as the bot's webhook, with secret as the value Telegram puts
// in HeaderSecret. Only messages and reactions are asked for (allowed_updates), and pending
// updates are kept so nothing written while the URL changed is lost.
func (c *Client) SetWebhook(ctx context.Context, token, url, secret string) error {
	body := map[string]any{
		"url":             url,
		"secret_token":    secret,
		"allowed_updates": AllowedUpdates,
		"max_connections": 40,
	}
	return c.call(ctx, token, "setWebhook", body, nil, false)
}

// WebhookInfo is the part of getWebhookInfo omni reads. Telegram's last_error_message is
// left out on purpose: it is free text and may hold a URL.
type WebhookInfo struct {
	URL                string `json:"url"`
	PendingUpdateCount int64  `json:"pending_update_count"`
	// LastErrorDate is the Unix time of the last failed delivery (0: none).
	LastErrorDate int64 `json:"last_error_date"`
	// AllowedUpdates is what the webhook was registered for; Telegram leaves it out when
	// it is every update but chat members, which reactions are not part of.
	AllowedUpdates []string `json:"allowed_updates"`
}

// GetWebhookInfo returns what Telegram has of the bot's webhook.
func (c *Client) GetWebhookInfo(ctx context.Context, token string) (WebhookInfo, error) {
	var w WebhookInfo
	err := c.call(ctx, token, "getWebhookInfo", struct{}{}, &w, false)
	return w, err
}

// itoa formats a Telegram id.
func itoa(n int64) string { return strconv.FormatInt(n, 10) }
