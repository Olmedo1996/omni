// Package call makes the calls of the AI assistant's external actions to the company's systems
// (spec 0064 §5.5): 3 s to connect, 10 s in all, at most 256 KB of answer, no redirects, no
// proxy and no address of a private network unless allowed.
package call

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/ai/app"
	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
)

var errPrivate = errors.New("call: private network")

// UserAgent names omni to the company's system.
const UserAgent = "omni-ai-actions/1.0"

// Caller implements app.Caller.
type Caller struct{ http *http.Client }

var _ app.Caller = (*Caller)(nil)

// New returns the caller; allowPrivate calls private networks (AI_ACTIONS_ALLOW_PRIVATE_NETWORK).
func New(allowPrivate bool) *Caller {
	dialer := &net.Dialer{Timeout: domain.ExternalConnectTimeout}
	if !allowPrivate {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || private(ip) {
				return errPrivate
			}
			return nil
		}
	}
	tr := &http.Transport{
		Proxy:                 nil, // a proxy would hide the dialed address
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   domain.ExternalConnectTimeout,
		ResponseHeaderTimeout: domain.ExternalTimeout,
		MaxIdleConns:          20,
		IdleConnTimeout:       30 * time.Second,
	}
	return &Caller{http: &http.Client{
		Transport:     tr,
		Timeout:       domain.ExternalTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func private(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

// Call implements app.Caller.
func (c *Caller) Call(ctx context.Context, r app.CallRequest) app.CallResponse {
	start := time.Now()
	var body io.Reader
	if r.Body != nil {
		body = bytes.NewReader(r.Body)
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, body)
	if err != nil {
		return app.CallResponse{Error: "invalid_url", Duration: time.Since(start)}
	}
	for k, v := range r.Headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", UserAgent)
	res, err := c.http.Do(req)
	if err != nil {
		return app.CallResponse{Error: classify(err), Duration: time.Since(start)}
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return app.CallResponse{Status: res.StatusCode, Error: "redirect", Duration: time.Since(start)}
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, domain.MaxExternalResponse+1))
	switch {
	case err != nil:
		return app.CallResponse{Status: res.StatusCode, Error: classify(err), Duration: time.Since(start)}
	case len(b) > domain.MaxExternalResponse:
		return app.CallResponse{Status: res.StatusCode, Error: "too_large", Duration: time.Since(start)}
	}
	return app.CallResponse{Status: res.StatusCode, Body: b, Duration: time.Since(start)}
}

// classify turns a transport error into a fixed code: no destination text is kept.
func classify(err error) string {
	var nerr net.Error
	var uerr *url.Error
	var terr *tls.CertificateVerificationError
	var rerr tls.RecordHeaderError
	switch {
	case errors.Is(err, errPrivate):
		return "private_network"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &nerr) && nerr.Timeout():
		return "timeout"
	case errors.As(err, &terr), errors.As(err, &rerr):
		return "tls"
	case errors.As(err, &uerr) && strings.Contains(uerr.Err.Error(), "no such host"):
		return "dns"
	default:
		return "connection_failed"
	}
}
