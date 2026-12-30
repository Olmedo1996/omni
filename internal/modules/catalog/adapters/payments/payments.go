// Package payments speaks to Mercado Pago and Stripe with the company's own keys (spec 0067
// part 2): it creates and expires the payment link of an order and verifies their notices.
// The base addresses can point at the fake of package paymentstest.
package payments

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
)

// The real APIs.
const (
	MercadoPagoBaseURL = "https://api.mercadopago.com"
	StripeBaseURL      = "https://api.stripe.com"
)

// maxBody bounds what omni reads of an answer.
const maxBody = 1 << 20

// Gateway implements app.Gateway.
type Gateway struct {
	HTTP            *http.Client
	MercadoPagoBase string
	StripeBase      string
	// Now is the clock of the signature tolerance of Stripe.
	Now func() time.Time
}

var _ app.Gateway = (*Gateway)(nil)

// New returns a gateway on the real APIs, or on others when the addresses are set.
func New(client *http.Client, mercadoPago, stripe string) *Gateway {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	if mercadoPago == "" {
		mercadoPago = MercadoPagoBaseURL
	}
	if stripe == "" {
		stripe = StripeBaseURL
	}
	return &Gateway{HTTP: client, MercadoPagoBase: strings.TrimRight(mercadoPago, "/"), StripeBase: strings.TrimRight(stripe, "/"), Now: time.Now}
}

// Check implements app.Gateway.
func (g *Gateway) Check(ctx context.Context, p domain.Provider, secret string) error {
	switch p {
	case domain.ProviderMercadoPago:
		return g.mpCheck(ctx, secret)
	case domain.ProviderStripe:
		return g.stripeCheck(ctx, secret)
	}
	return domain.ErrNotFound
}

// CreateLink implements app.Gateway.
func (g *Gateway) CreateLink(ctx context.Context, p domain.Provider, secret string, c domain.Checkout) (domain.Link, error) {
	switch p {
	case domain.ProviderMercadoPago:
		return g.mpCreate(ctx, secret, c)
	case domain.ProviderStripe:
		return g.stripeCreate(ctx, secret, c)
	}
	return domain.Link{}, domain.ErrNotFound
}

// ExpireLink implements app.Gateway.
func (g *Gateway) ExpireLink(ctx context.Context, p domain.Provider, secret, linkID string) error {
	switch p {
	case domain.ProviderMercadoPago:
		return g.mpExpire(ctx, secret, linkID)
	case domain.ProviderStripe:
		return g.stripeExpire(ctx, secret, linkID)
	}
	return domain.ErrNotFound
}

// ReadNotice implements app.Gateway.
func (g *Gateway) ReadNotice(ctx context.Context, p domain.Provider, k app.Keys, r app.NoticeRequest) (domain.Notice, bool, error) {
	switch p {
	case domain.ProviderMercadoPago:
		return g.mpNotice(ctx, k, r)
	case domain.ProviderStripe:
		return g.stripeNotice(k, r)
	}
	return domain.Notice{}, false, domain.ErrNotFound
}

// do sends a request and decodes a JSON answer into out. A 401 or 403 is ErrProviderRejected,
// as is a 4xx; a 5xx or a failed call is ErrProviderUnavailable. The answer's text is never
// in the error: it can echo what was sent.
func (g *Gateway) do(req *http.Request, out any) error {
	res, err := g.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %s", domain.ErrProviderUnavailable, req.URL.Host)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	switch {
	case err != nil, res.StatusCode >= 500:
		return fmt.Errorf("%w: status %d", domain.ErrProviderUnavailable, res.StatusCode)
	case res.StatusCode >= 400:
		return fmt.Errorf("%w: status %d", domain.ErrProviderRejected, res.StatusCode)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("%w: unreadable answer", domain.ErrProviderUnavailable)
	}
	return nil
}

func jsonRequest(ctx context.Context, method, url, secret string, body any) (*http.Request, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// signature reads "ts=…,v1=…" (Mercado Pago) or "t=…,v1=…" (Stripe): the time and every v1.
func signature(header, timeKey string) (string, []string) {
	var ts string
	var v1 []string
	for _, part := range strings.Split(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case timeKey:
			ts = v
		case "v1":
			v1 = append(v1, v)
		}
	}
	return ts, v1
}

// signedBy reports whether one of sigs is the hex HMAC-SHA256 of msg with secret.
func signedBy(secret, msg string, sigs []string) bool {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	want := m.Sum(nil)
	for _, s := range sigs {
		got, err := hex.DecodeString(s)
		if err == nil && hmac.Equal(got, want) {
			return true
		}
	}
	return false
}

// Sign is the hex HMAC-SHA256 the providers send; the fake uses it to sign its notices.
func Sign(secret, msg string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

// linkOK checks the address of a link: https, or http too from a fake.
func (g *Gateway) linkOK(u string, fake bool) bool {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" || p.User != nil || len(u) > 2000 {
		return false
	}
	return p.Scheme == "https" || (fake && p.Scheme == "http")
}

var errBadNotice = errors.New("payments: unreadable notice")
