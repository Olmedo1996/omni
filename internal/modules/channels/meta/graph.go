package meta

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
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Default hosts of Meta's APIs: the Graph API for Messenger and Instagram's own API for
// Instagram with Instagram Login (spec 0051 §5.1).
const (
	DefaultFacebookURL  = "https://graph.facebook.com"
	DefaultInstagramURL = "https://graph.instagram.com"
	DefaultVersion      = "v24.0"
)

// maxResponseBytes bounds what is read of an answer.
const maxResponseBytes = 1 << 20

// Client calls Meta. It never logs: errors carry status and codes only, never the token,
// the body or Meta's message text (which can echo what was sent).
type Client struct {
	FacebookURL  string
	InstagramURL string
	Version      string
	HTTP         *http.Client
	// Files moves file bodies (downloads and uploads), with a longer timeout.
	Files *http.Client
	// AnyMediaHost lets Download read from any host: only for the fake (tests and local
	// trials), never in production.
	AnyMediaHost bool
}

// NewClient returns a client with bounded timeouts. Empty values use Meta's defaults.
func NewClient(facebookURL, instagramURL, version string) *Client {
	if facebookURL == "" {
		facebookURL = DefaultFacebookURL
	}
	if instagramURL == "" {
		instagramURL = DefaultInstagramURL
	}
	if version == "" {
		version = DefaultVersion
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, Proxy: http.ProxyFromEnvironment}
	return &Client{
		FacebookURL:  strings.TrimRight(facebookURL, "/"),
		InstagramURL: strings.TrimRight(instagramURL, "/"),
		Version:      version,
		HTTP:         &http.Client{Timeout: 15 * time.Second, Transport: transport},
		Files:        &http.Client{Timeout: 2 * time.Minute, Transport: transport},
	}
}

// Class says what to do with a failed call.
type Class string

// The classes of failure.
const (
	// ClassRetry: nothing was done at Meta (rate limit, server error, network before the
	// request was written). Trying again later is safe.
	ClassRetry Class = "retry"
	// ClassPermanent: Meta refused the request and will refuse it again.
	ClassPermanent Class = "permanent"
	// ClassToken: Meta does not accept the access token (expired, revoked).
	ClassToken Class = "token"
	// ClassUnknown: the request was written but no answer came; Meta may have acted on it.
	ClassUnknown Class = "unknown"
)

// Error is a failed call. Code is Meta's error code (0 when there is none).
type Error struct {
	Class   Class
	Status  int
	Code    int
	Subcode int
}

func (e *Error) Error() string {
	return fmt.Sprintf("meta: call failed: class=%s status=%d code=%d", e.Class, e.Status, e.Code)
}

// CodeString is the code to store on a failed message ("551"), or the HTTP status when
// Meta gave no code ("http_503"), or the class.
func (e *Error) CodeString() string {
	switch {
	case e.Code != 0 && e.Subcode != 0:
		return strconv.Itoa(e.Code) + "_" + strconv.Itoa(e.Subcode)
	case e.Code != 0:
		return strconv.Itoa(e.Code)
	case e.Status != 0:
		return "http_" + strconv.Itoa(e.Status)
	}
	return string(e.Class)
}

// Meta error codes with a meaning of their own (Messenger Platform error codes).
const (
	CodeTokenInvalid = 190
	codeTemporary    = 2
	codeTooManyCalls = 4
	codeUserLimit    = 17
	codeAppLimit     = 32
	codeRateLimit    = 613
	codeThrottled    = 80006
	// CodeUnavailable: the person cannot receive messages now (blocked the page, the
	// window closed or the account is gone).
	CodeUnavailable = 551
	// CodeWindow with SubcodeOutsideWindow: the message was sent outside the window.
	CodeWindow           = 10
	SubcodeOutsideWindow = 2018278
)

// classify turns an HTTP status and Meta's code into a Class.
func classify(status, code int) Class {
	switch {
	case code == CodeTokenInvalid || status == http.StatusUnauthorized:
		return ClassToken
	case code == codeTemporary || code == codeTooManyCalls || code == codeUserLimit || code == codeAppLimit ||
		code == codeRateLimit || code == codeThrottled:
		return ClassRetry
	case status == http.StatusTooManyRequests || status >= 500:
		return ClassRetry
	}
	return ClassPermanent
}

type apiError struct {
	Error struct {
		Code    int `json:"code"`
		Subcode int `json:"error_subcode"`
	} `json:"error"`
}

// call makes one JSON request to base ("" for the Graph API) at path relative to the
// version ("123/messages"). out, when not nil, receives the decoded answer.
func (c *Client) call(ctx context.Context, base, method, path, token string, query url.Values, body, out any) error {
	var reader io.Reader
	contentType := ""
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return &Error{Class: ClassPermanent}
		}
		reader, contentType = bytes.NewReader(b), "application/json"
	}
	return c.send(ctx, c.HTTP, base, method, path, token, query, contentType, reader, out)
}

// send makes one request with a body already encoded as contentType.
func (c *Client) send(ctx context.Context, hc *http.Client, base, method, path, token string, query url.Values,
	contentType string, body io.Reader, out any) error {
	u := base + "/" + c.Version + "/" + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var written atomic.Bool // set by the transport's goroutine
	trace := &httptrace.ClientTrace{WroteRequest: func(httptrace.WroteRequestInfo) { written.Store(true) }}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), method, u, body)
	if err != nil {
		return &Error{Class: ClassPermanent}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := hc.Do(req)
	if err != nil {
		if written.Load() && method == http.MethodPost {
			return &Error{Class: ClassUnknown}
		}
		return &Error{Class: ClassRetry}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		if method == http.MethodPost {
			return &Error{Class: ClassUnknown, Status: resp.StatusCode}
		}
		return &Error{Class: ClassRetry, Status: resp.StatusCode}
	}
	if resp.StatusCode >= 300 {
		var ae apiError
		_ = json.Unmarshal(raw, &ae)
		e := &Error{Class: classify(resp.StatusCode, ae.Error.Code), Status: resp.StatusCode, Code: ae.Error.Code, Subcode: ae.Error.Subcode}
		observeAPIError(ctx, e)
		return e
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			if method == http.MethodPost {
				return &Error{Class: ClassUnknown, Status: resp.StatusCode}
			}
			return &Error{Class: ClassRetry, Status: resp.StatusCode}
		}
	}
	return nil
}

// AsError returns the *Error inside err, if any.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
