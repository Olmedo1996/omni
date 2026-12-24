// Package send posts webhook deliveries to their destinations (spec 0043): ten seconds per
// try, no redirects, no proxy, and no address of a private network unless allowed.
package send

import (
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

	"github.com/Olmedo1996/omni/internal/modules/webhooks/app"
	"github.com/Olmedo1996/omni/internal/modules/webhooks/domain"
)

var errPrivate = errors.New("send: private network")

// UserAgent names omni to the destination.
const UserAgent = "omni-webhooks/1.0"

// Sender implements app.Sender.
type Sender struct{ http *http.Client }

var _ app.Sender = (*Sender)(nil)

// New returns the sender. allowPrivate posts to private networks (WEBHOOK_ALLOW_PRIVATE_NETWORK).
func New(allowPrivate bool) *Sender {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if !allowPrivate {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || domain.Private(ip) {
				return errPrivate
			}
			return nil
		}
	}
	tr := &http.Transport{
		Proxy:                 nil, // a proxy would hide the dialed address
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: domain.Timeout,
		MaxIdleConns:          20,
		IdleConnTimeout:       30 * time.Second,
	}
	return &Sender{http: &http.Client{
		Transport:     tr,
		Timeout:       domain.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Send implements app.Sender. The answer's body is read up to 64 KB and dropped.
func (s *Sender) Send(ctx context.Context, r app.Request) app.Response {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.URL, strings.NewReader(r.Body))
	if err != nil {
		return app.Response{Error: "invalid_url", Duration: time.Since(start)}
	}
	for k, v := range r.Headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", UserAgent)
	res, err := s.http.Do(req)
	if err != nil {
		return app.Response{Error: classify(err), Duration: time.Since(start)}
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	return app.Response{Code: res.StatusCode, Duration: time.Since(start)}
}

// classify turns a transport error into a fixed code: no destination text is stored.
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
