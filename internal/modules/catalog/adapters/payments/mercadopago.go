package payments

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
)

func (g *Gateway) mpCheck(ctx context.Context, secret string) error {
	req, err := jsonRequest(ctx, http.MethodGet, g.MercadoPagoBase+"/users/me", secret, nil)
	if err != nil {
		return err
	}
	return g.do(req, nil)
}

type mpItem struct {
	Title      string      `json:"title"`
	Quantity   int         `json:"quantity"`
	UnitPrice  json.Number `json:"unit_price"`
	CurrencyID string      `json:"currency_id"`
}

type mpPreference struct {
	Items             []mpItem          `json:"items"`
	ExternalReference string            `json:"external_reference"`
	NotificationURL   string            `json:"notification_url,omitempty"`
	BackURLs          map[string]string `json:"back_urls,omitempty"`
	Metadata          map[string]string `json:"metadata,omitempty"`
}

func (g *Gateway) mpCreate(ctx context.Context, secret string, c domain.Checkout) (domain.Link, error) {
	body := mpPreference{
		Items: []mpItem{{Title: c.Title, Quantity: 1, UnitPrice: json.Number(domain.MajorUnits(c.TotalMinor, c.Currency)),
			CurrencyID: strings.ToUpper(c.Currency)}},
		ExternalReference: c.IdempotencyKey, NotificationURL: c.NotifyURL,
		Metadata: map[string]string{"order_id": c.OrderID.String()},
	}
	if c.ReturnURL != "" {
		body.BackURLs = map[string]string{"success": c.ReturnURL, "pending": c.ReturnURL, "failure": c.ReturnURL}
	}
	req, err := jsonRequest(ctx, http.MethodPost, g.MercadoPagoBase+"/checkout/preferences", secret, body)
	if err != nil {
		return domain.Link{}, err
	}
	req.Header.Set("X-Idempotency-Key", c.IdempotencyKey)
	var out struct {
		ID        string `json:"id"`
		InitPoint string `json:"init_point"`
	}
	if err := g.do(req, &out); err != nil {
		return domain.Link{}, err
	}
	if out.ID == "" || !g.linkOK(out.InitPoint, g.MercadoPagoBase != MercadoPagoBaseURL) {
		return domain.Link{}, domain.ErrProviderUnavailable
	}
	return domain.Link{ID: out.ID, URL: out.InitPoint}, nil
}

func (g *Gateway) mpExpire(ctx context.Context, secret, id string) error {
	now := g.Now().UTC().Format("2006-01-02T15:04:05.000-07:00")
	req, err := jsonRequest(ctx, http.MethodPut, g.MercadoPagoBase+"/checkout/preferences/"+url.PathEscape(id), secret,
		map[string]any{"expires": true, "expiration_date_to": now})
	if err != nil {
		return err
	}
	return g.do(req, nil)
}

// mpNotice verifies a notice of Mercado Pago and reads its payment with the company's key:
// the notice says only which payment changed. The signature covers
// "id:<data.id>;request-id:<x-request-id>;ts:<ts>;", a missing value left out.
func (g *Gateway) mpNotice(ctx context.Context, k app.Keys, r app.NoticeRequest) (domain.Notice, bool, error) {
	q := url.Values(r.Query)
	var body struct {
		Type   string `json:"type"`
		Action string `json:"action"`
		Data   struct {
			ID json.RawMessage `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(r.Body, &body)
	dataID := q.Get("data.id")
	if dataID == "" {
		dataID = strings.Trim(string(body.Data.ID), `"`)
	}
	ts, sigs := signature(r.Header.Get("X-Signature"), "ts")
	if ts == "" || len(sigs) == 0 {
		return domain.Notice{}, false, app.ErrBadSignature
	}
	var manifest strings.Builder
	if dataID != "" {
		manifest.WriteString("id:" + strings.ToLower(dataID) + ";")
	}
	if rid := r.Header.Get("X-Request-Id"); rid != "" {
		manifest.WriteString("request-id:" + rid + ";")
	}
	manifest.WriteString("ts:" + ts + ";")
	if !signedBy(k.WebhookSecret, manifest.String(), sigs) {
		return domain.Notice{}, false, app.ErrBadSignature
	}
	topic := body.Type
	if topic == "" {
		topic = q.Get("type")
	}
	if topic != "payment" || dataID == "" {
		return domain.Notice{}, false, nil
	}
	req, err := jsonRequest(ctx, http.MethodGet, g.MercadoPagoBase+"/v1/payments/"+url.PathEscape(dataID), k.Secret, nil)
	if err != nil {
		return domain.Notice{}, false, err
	}
	var pay struct {
		ID                json.Number `json:"id"`
		Status            string      `json:"status"`
		ExternalReference string      `json:"external_reference"`
		TransactionAmount json.Number `json:"transaction_amount"`
		CurrencyID        string      `json:"currency_id"`
	}
	if err := g.do(req, &pay); err != nil {
		return domain.Notice{}, false, err
	}
	order, ok := domain.ParsePaymentRef(pay.ExternalReference)
	if !ok {
		return domain.Notice{}, false, nil // not a link of omni
	}
	amount, ok := domain.MinorUnits(pay.TransactionAmount.String(), pay.CurrencyID)
	if !ok {
		amount = -1 // an amount omni cannot read never matches
	}
	id := pay.ID.String()
	if id == "" {
		id = dataID
	}
	if len(id) > 200 {
		return domain.Notice{}, false, errBadNotice
	}
	return domain.Notice{PaymentID: id, OrderID: order, Ref: pay.ExternalReference, Paid: pay.Status == "approved",
		Currency: pay.CurrencyID, AmountMinor: amount}, true, nil
}
