package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
)

// dLocal Go (spec 0068): the API key and the secret key go together as a bearer token, the
// customer pays at the payment's redirect_url, and dLocal Go calls the notification_url of
// each payment. The notice carries no signature omni can check, so omni reads the payment with
// the company's keys and believes only that. For dLocal Go, the account's Secret is the secret
// key and WebhookSecret the API key.

func (g *Gateway) dlocalBase(test bool) string {
	if test {
		return g.DlocalGoTestBase
	}
	return g.DlocalGoBase
}

func (g *Gateway) dlocalRequest(ctx context.Context, a app.Account, method, path string, body any) (*http.Request, error) {
	return jsonRequest(ctx, method, g.dlocalBase(a.Test)+path, a.WebhookSecret+":"+a.Secret, body)
}

// dlocalCheck reads a payment that does not exist: good keys get a 404, bad ones a 401.
func (g *Gateway) dlocalCheck(ctx context.Context, a app.Account) error {
	req, err := g.dlocalRequest(ctx, a, http.MethodGet, "/v1/payments/omni-key-check", nil)
	if err != nil {
		return err
	}
	res, err := g.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %s", domain.ErrProviderUnavailable, req.URL.Host)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxBody))
	switch {
	case res.StatusCode >= 500:
		return fmt.Errorf("%w: status %d", domain.ErrProviderUnavailable, res.StatusCode)
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: status %d", domain.ErrProviderRejected, res.StatusCode)
	}
	return nil
}

type dlocalPayment struct {
	ID          string      `json:"id"`
	Status      string      `json:"status"`
	OrderID     string      `json:"order_id"`
	Amount      json.Number `json:"amount"`
	Currency    string      `json:"currency"`
	RedirectURL string      `json:"redirect_url"`
}

func (g *Gateway) dlocalCreate(ctx context.Context, a app.Account, c domain.Checkout) (domain.Link, error) {
	country := domain.DlocalCountry(c.Currency)
	if country == "" {
		return domain.Link{}, domain.ErrProviderCurrency
	}
	body := map[string]any{
		"amount": json.Number(domain.MajorUnits(c.TotalMinor, c.Currency)), "currency": strings.ToUpper(c.Currency),
		"country": country, "order_id": c.IdempotencyKey, "description": c.Title,
		"notification_url": c.NotifyURL, "success_url": c.ReturnURL, "back_url": c.ReturnURL,
	}
	req, err := g.dlocalRequest(ctx, a, http.MethodPost, "/v1/payments", body)
	if err != nil {
		return domain.Link{}, err
	}
	var out dlocalPayment
	if err := g.do(req, &out); err != nil {
		return domain.Link{}, err
	}
	if out.ID == "" || len(out.ID) > 200 || !g.linkOK(out.RedirectURL, g.fake[domain.ProviderDlocalGo]) {
		return domain.Link{}, domain.ErrProviderUnavailable
	}
	return domain.Link{ID: out.ID, URL: out.RedirectURL}, nil
}

// dlocalNotice reads the payment the notice names with the company's keys.
func (g *Gateway) dlocalNotice(ctx context.Context, a app.Account, r app.NoticeRequest) (domain.Notice, bool, error) {
	var body struct {
		PaymentID string `json:"payment_id"`
		ID        string `json:"id"`
	}
	_ = json.Unmarshal(r.Body, &body)
	id := body.PaymentID
	if id == "" {
		id = body.ID
	}
	if id == "" {
		id = url.Values(r.Query).Get("payment_id")
	}
	if id == "" || len(id) > 200 {
		return domain.Notice{}, false, nil
	}
	req, err := g.dlocalRequest(ctx, a, http.MethodGet, "/v1/payments/"+url.PathEscape(id), nil)
	if err != nil {
		return domain.Notice{}, false, err
	}
	var pay dlocalPayment
	if err := g.do(req, &pay); err != nil {
		if errors.Is(err, domain.ErrProviderRejected) {
			return domain.Notice{}, false, nil // not a payment of this account
		}
		return domain.Notice{}, false, err
	}
	order, ok := domain.ParsePaymentRef(pay.OrderID)
	if !ok || (pay.ID != "" && pay.ID != id) {
		return domain.Notice{}, false, nil // not a link of omni
	}
	amount, ok := domain.MinorUnits(pay.Amount.String(), pay.Currency)
	if !ok {
		amount = -1
	}
	return domain.Notice{PaymentID: id, LinkID: id, OrderID: order, Ref: pay.OrderID, Paid: pay.Status == "PAID",
		Currency: pay.Currency, AmountMinor: amount}, true, nil
}
