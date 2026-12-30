// Package payments speaks to the payment providers with the company's own keys: Mercado Pago
// and Stripe (spec 0067 part 2), Bancard, Pagopar and dLocal Go (spec 0068). It creates and
// expires the payment link of an order and verifies the notices. The base addresses can point
// at the fake of package paymentstest.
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

// The real APIs. Bancard and dLocal Go have their own address for test keys; Pagopar's
// payment page is on another host than its API.
const (
	MercadoPagoBaseURL     = "https://api.mercadopago.com"
	StripeBaseURL          = "https://api.stripe.com"
	BancardBaseURL         = "https://vpos.infonet.com.py"
	BancardTestBaseURL     = "https://vpos.infonet.com.py:8888"
	PagoparBaseURL         = "https://api.pagopar.com"
	PagoparCheckoutBaseURL = "https://www.pagopar.com"
	DlocalGoBaseURL        = "https://api.dlocalgo.com"
	DlocalGoTestBaseURL    = "https://api-sbx.dlocalgo.com"
)

// BancardPagePath is where omni serves the page with Bancard's payment form; the process id
// of the payment follows, and "?test=1" for test keys.
const BancardPagePath = "/webhooks/payments/bancard/checkout/"

// Bases are the addresses of the providers; an empty one is the real API. A Bancard, Pagopar
// or dLocal Go address set here serves the test keys too, as the fake does.
type Bases struct {
	MercadoPago, Stripe, Bancard, Pagopar, DlocalGo string
	// Public is omni's own address, for the page of Bancard's form.
	Public string
}

// maxBody bounds what omni reads of an answer.
const maxBody = 1 << 20

// Gateway implements app.Gateway.
type Gateway struct {
	HTTP            *http.Client
	MercadoPagoBase string
	StripeBase      string
	// Bancard and dLocal Go: the live address and the test one (the same with a fake).
	BancardBase, BancardTestBase   string
	PagoparBase, PagoparCheckout   string
	DlocalGoBase, DlocalGoTestBase string
	// PublicBase is omni's own address, where the page of Bancard's form is.
	PublicBase string
	// fake is set when the Bancard, Pagopar or dLocal Go address is not the real one.
	fake map[domain.Provider]bool
	// Now is the clock of the signature tolerance of Stripe.
	Now func() time.Time
}

var _ app.Gateway = (*Gateway)(nil)

// New returns a gateway on the real APIs, or on others when the addresses are set.
func New(client *http.Client, b Bases) *Gateway {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	or := func(v, def string) string {
		if v == "" {
			return def
		}
		return strings.TrimRight(v, "/")
	}
	g := &Gateway{HTTP: client, MercadoPagoBase: or(b.MercadoPago, MercadoPagoBaseURL), StripeBase: or(b.Stripe, StripeBaseURL),
		BancardBase: or(b.Bancard, BancardBaseURL), BancardTestBase: or(b.Bancard, BancardTestBaseURL),
		PagoparBase: or(b.Pagopar, PagoparBaseURL), PagoparCheckout: or(b.Pagopar, PagoparCheckoutBaseURL),
		DlocalGoBase: or(b.DlocalGo, DlocalGoBaseURL), DlocalGoTestBase: or(b.DlocalGo, DlocalGoTestBaseURL),
		PublicBase: strings.TrimRight(b.Public, "/"), Now: time.Now,
		fake: map[domain.Provider]bool{domain.ProviderBancard: b.Bancard != "", domain.ProviderPagopar: b.Pagopar != "",
			domain.ProviderDlocalGo: b.DlocalGo != ""}}
	return g
}

// Check implements app.Gateway.
func (g *Gateway) Check(ctx context.Context, p domain.Provider, a app.Account) error {
	switch p {
	case domain.ProviderMercadoPago:
		return g.mpCheck(ctx, a.Secret)
	case domain.ProviderStripe:
		return g.stripeCheck(ctx, a.Secret)
	case domain.ProviderBancard:
		return g.bancardCheck(ctx, a)
	case domain.ProviderPagopar:
		return g.pagoparCheck(ctx, a)
	case domain.ProviderDlocalGo:
		return g.dlocalCheck(ctx, a)
	}
	return domain.ErrNotFound
}

// CreateLink implements app.Gateway.
func (g *Gateway) CreateLink(ctx context.Context, p domain.Provider, a app.Account, c domain.Checkout) (domain.Link, error) {
	switch p {
	case domain.ProviderMercadoPago:
		return g.mpCreate(ctx, a.Secret, c)
	case domain.ProviderStripe:
		return g.stripeCreate(ctx, a.Secret, c)
	case domain.ProviderBancard:
		return g.bancardCreate(ctx, a, c)
	case domain.ProviderPagopar:
		return g.pagoparCreate(ctx, a, c)
	case domain.ProviderDlocalGo:
		return g.dlocalCreate(ctx, a, c)
	}
	return domain.Link{}, domain.ErrNotFound
}

// ExpireLink implements app.Gateway. Bancard, Pagopar and dLocal Go publish no way to close
// a payment that was not paid: their links stay until they expire by themselves.
func (g *Gateway) ExpireLink(ctx context.Context, p domain.Provider, a app.Account, linkID string) error {
	switch p {
	case domain.ProviderMercadoPago:
		return g.mpExpire(ctx, a.Secret, linkID)
	case domain.ProviderStripe:
		return g.stripeExpire(ctx, a.Secret, linkID)
	case domain.ProviderBancard, domain.ProviderPagopar, domain.ProviderDlocalGo:
		return nil
	}
	return domain.ErrNotFound
}

// ReadNotice implements app.Gateway.
func (g *Gateway) ReadNotice(ctx context.Context, p domain.Provider, a app.Account, r app.NoticeRequest) (domain.Notice, bool, domain.Ack, error) {
	var (
		n   domain.Notice
		ok  bool
		err error
	)
	switch p {
	case domain.ProviderMercadoPago:
		n, ok, err = g.mpNotice(ctx, a.Keys, r)
	case domain.ProviderStripe:
		n, ok, err = g.stripeNotice(a.Keys, r)
	case domain.ProviderBancard:
		return g.bancardNotice(a, r)
	case domain.ProviderPagopar:
		return g.pagoparNotice(ctx, a, r)
	case domain.ProviderDlocalGo:
		n, ok, err = g.dlocalNotice(ctx, a, r)
	default:
		return domain.Notice{}, false, nil, domain.ErrNotFound
	}
	return n, ok, nil, err
}

// BancardScript is the address of Bancard's payment form for live or test keys.
func (g *Gateway) BancardScript(test bool) string {
	base := g.BancardBase
	if test {
		base = g.BancardTestBase
	}
	return base + "/checkout/javascript/dist/bancard-checkout-4.0.0.js"
}

// BancardOrigin is the origin of Bancard's form, for the page's content policy.
func (g *Gateway) BancardOrigin(test bool) string {
	base := g.BancardBase
	if test {
		base = g.BancardTestBase
	}
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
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
