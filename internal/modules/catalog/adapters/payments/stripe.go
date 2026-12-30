package payments

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
)

// stripeTolerance is how old a signed notice of Stripe may be.
const stripeTolerance = 5 * time.Minute

func (g *Gateway) stripeRequest(ctx context.Context, method, path, secret string, form url.Values) (*http.Request, error) {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req, err := http.NewRequestWithContext(ctx, method, g.StripeBase+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return req, nil
}

func (g *Gateway) stripeCheck(ctx context.Context, secret string) error {
	req, err := g.stripeRequest(ctx, http.MethodGet, "/v1/balance", secret, nil)
	if err != nil {
		return err
	}
	return g.do(req, nil)
}

func (g *Gateway) stripeCreate(ctx context.Context, secret string, c domain.Checkout) (domain.Link, error) {
	f := url.Values{}
	f.Set("mode", "payment")
	f.Set("line_items[0][quantity]", "1")
	f.Set("line_items[0][price_data][currency]", strings.ToLower(c.Currency))
	f.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(c.TotalMinor, 10))
	f.Set("line_items[0][price_data][product_data][name]", c.Title)
	f.Set("client_reference_id", c.IdempotencyKey)
	f.Set("metadata[order_id]", c.OrderID.String())
	f.Set("metadata[omni_ref]", c.IdempotencyKey)
	if c.ReturnURL != "" {
		f.Set("success_url", c.ReturnURL)
		f.Set("cancel_url", c.ReturnURL)
	}
	req, err := g.stripeRequest(ctx, http.MethodPost, "/v1/checkout/sessions", secret, f)
	if err != nil {
		return domain.Link{}, err
	}
	req.Header.Set("Idempotency-Key", c.IdempotencyKey)
	var out struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := g.do(req, &out); err != nil {
		return domain.Link{}, err
	}
	if out.ID == "" || !g.linkOK(out.URL, g.StripeBase != StripeBaseURL) {
		return domain.Link{}, domain.ErrProviderUnavailable
	}
	return domain.Link{ID: out.ID, URL: out.URL}, nil
}

func (g *Gateway) stripeExpire(ctx context.Context, secret, id string) error {
	req, err := g.stripeRequest(ctx, http.MethodPost, "/v1/checkout/sessions/"+url.PathEscape(id)+"/expire", secret, url.Values{})
	if err != nil {
		return err
	}
	return g.do(req, nil)
}

// stripeNotice verifies a notice of Stripe: Stripe-Signature carries t and v1, the hex
// HMAC-SHA256 of "<t>.<body>" with the endpoint's secret, at most five minutes old.
func (g *Gateway) stripeNotice(k app.Keys, r app.NoticeRequest) (domain.Notice, bool, error) {
	ts, sigs := signature(r.Header.Get("Stripe-Signature"), "t")
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || len(sigs) == 0 || !signedBy(k.WebhookSecret, ts+"."+string(r.Body), sigs) {
		return domain.Notice{}, false, app.ErrBadSignature
	}
	if age := g.Now().Sub(time.Unix(sec, 0)); age > stripeTolerance || age < -stripeTolerance {
		return domain.Notice{}, false, app.ErrBadSignature
	}
	var ev struct {
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID                string            `json:"id"`
				Object            string            `json:"object"`
				PaymentStatus     string            `json:"payment_status"`
				ClientReferenceID string            `json:"client_reference_id"`
				AmountTotal       *int64            `json:"amount_total"`
				Currency          string            `json:"currency"`
				Metadata          map[string]string `json:"metadata"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.Body, &ev); err != nil {
		return domain.Notice{}, false, nil
	}
	switch ev.Type {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
	default:
		return domain.Notice{}, false, nil
	}
	o := ev.Data.Object
	ref := o.ClientReferenceID
	order, ok := domain.ParsePaymentRef(ref)
	if !ok || o.ID == "" {
		return domain.Notice{}, false, nil
	}
	if id, err := uuid.Parse(o.Metadata["order_id"]); err == nil && id != order {
		return domain.Notice{}, false, nil
	}
	amount := int64(-1) // never matches
	if o.AmountTotal != nil {
		amount = *o.AmountTotal
	}
	return domain.Notice{PaymentID: o.ID, OrderID: order, Ref: ref, Paid: o.PaymentStatus == "paid",
		Currency: o.Currency, AmountMinor: amount}, true, nil
}
