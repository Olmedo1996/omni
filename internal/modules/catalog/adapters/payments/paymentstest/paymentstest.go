// Package paymentstest is a fake Mercado Pago and Stripe for tests and local trials (spec
// 0067 part 2). It answers the few calls omni makes to each one, and serves a checkout page
// for every link with a "Pagar" button: pressing it approves the payment and sends the
// provider's signed notice, as the real services do.
//
//   - Mercado Pago sends its notice to the notification_url of the preference.
//   - Stripe sends it to the address set on the fake's home page (or with SetStripeWebhook),
//     as a real Stripe account sends it to the endpoint set in its dashboard.
//
// It accepts the keys MercadoPagoToken and StripeKey and signs with MercadoPagoSecret and
// StripeSecret, unless Options name others.
package paymentstest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments"
)

// The keys of the fake.
const (
	MercadoPagoToken  = "APP_USR-fake-mercadopago-0000" //nolint:gosec // the fake's own key
	MercadoPagoSecret = "mp-fake-webhook-secret-0000"   //nolint:gosec // the fake's own key
	StripeKey         = "sk_test_fake_stripe_0000"
	StripeSecret      = "whsec_fake_stripe_0000" //nolint:gosec // the fake's own key
)

// Options change the keys of the fake.
type Options struct {
	MercadoPagoToken, MercadoPagoSecret, StripeKey, StripeSecret string
	// StripeWebhook is where Stripe's notices go.
	StripeWebhook string
	// Client sends the notices; http.DefaultClient when nil.
	Client *http.Client
}

// Link is a link the fake made: a Mercado Pago preference or a Stripe checkout session.
type Link struct {
	Provider   string
	ID         string
	Ref        string
	OrderID    string
	Title      string
	Currency   string
	Amount     string // Mercado Pago: a decimal; Stripe: minor units
	NotifyURL  string
	ReturnURL  string
	Expired    bool
	Paid       bool
	PaymentID  string
	Idempotent string
}

// Fake is the fake. Use New.
type Fake struct {
	mu      sync.Mutex
	o       Options
	links   map[string]*Link // by id
	order   []string
	byKey   map[string]string
	payment map[string]*Link // Mercado Pago payment id
	creates int
	mux     *http.ServeMux
}

// New returns the fake.
func New(o Options) *Fake {
	if o.MercadoPagoToken == "" {
		o.MercadoPagoToken = MercadoPagoToken
	}
	if o.MercadoPagoSecret == "" {
		o.MercadoPagoSecret = MercadoPagoSecret
	}
	if o.StripeKey == "" {
		o.StripeKey = StripeKey
	}
	if o.StripeSecret == "" {
		o.StripeSecret = StripeSecret
	}
	if o.Client == nil {
		o.Client = &http.Client{Timeout: 10 * time.Second}
	}
	f := &Fake{o: o, links: map[string]*Link{}, byKey: map[string]string{}, payment: map[string]*Link{}, mux: http.NewServeMux()}
	f.mux.HandleFunc("GET /users/me", f.auth(f.mpToken, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"id": 1, "nickname": "FAKE"})
	}))
	f.mux.HandleFunc("POST /checkout/preferences", f.auth(f.mpToken, f.mpCreate))
	f.mux.HandleFunc("PUT /checkout/preferences/{id}", f.auth(f.mpToken, f.expire))
	f.mux.HandleFunc("GET /v1/payments/{id}", f.auth(f.mpToken, f.mpPayment))
	f.mux.HandleFunc("GET /v1/balance", f.auth(f.stripeKey, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"object": "balance"})
	}))
	f.mux.HandleFunc("POST /v1/checkout/sessions", f.auth(f.stripeKey, f.stripeCreate))
	f.mux.HandleFunc("POST /v1/checkout/sessions/{id}/expire", f.auth(f.stripeKey, f.expire))
	f.mux.HandleFunc("GET /pay/{id}", f.page)
	f.mux.HandleFunc("POST /pay/{id}", f.pay)
	f.mux.HandleFunc("GET /{$}", f.home)
	f.mux.HandleFunc("POST /{$}", f.setHome)
	return f
}

// ServeHTTP serves the fake.
func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) { f.mux.ServeHTTP(w, r) }

// SetStripeWebhook sets where Stripe's notices go.
func (f *Fake) SetStripeWebhook(u string) {
	f.mu.Lock()
	f.o.StripeWebhook = u
	f.mu.Unlock()
}

// Links returns a copy of every link, the newest last.
func (f *Fake) Links() []Link {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Link, 0, len(f.order))
	for _, id := range f.order {
		out = append(out, *f.links[id])
	}
	return out
}

// Get returns a copy of a link by its id.
func (f *Fake) Get(id string) (Link, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	l, ok := f.links[id]
	if !ok {
		return Link{}, false
	}
	return *l, true
}

// Creates counts the links really made: the same idempotency key makes one.
func (f *Fake) Creates() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.creates
}

func (f *Fake) mpToken() string   { return f.o.MercadoPagoToken }
func (f *Fake) stripeKey() string { return f.o.StripeKey }

func (f *Fake) auth(key func() string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key() {
			http.Error(w, `{"message":"invalid credentials"}`, http.StatusUnauthorized)
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func base(r *http.Request) string { return "http://" + r.Host }

// remember stores a new link, or returns the one of the same idempotency key.
func (f *Fake) remember(key string, l *Link) *Link {
	f.mu.Lock()
	defer f.mu.Unlock()
	if key != "" {
		if id, ok := f.byKey[l.Provider+key]; ok {
			return f.links[id]
		}
		f.byKey[l.Provider+key] = l.ID
	}
	f.creates++
	f.links[l.ID] = l
	f.order = append(f.order, l.ID)
	return l
}

func (f *Fake) mpCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Items []struct {
			Title      string      `json:"title"`
			Quantity   int         `json:"quantity"`
			UnitPrice  json.Number `json:"unit_price"`
			CurrencyID string      `json:"currency_id"`
		} `json:"items"`
		ExternalReference string            `json:"external_reference"`
		NotificationURL   string            `json:"notification_url"`
		BackURLs          map[string]string `json:"back_urls"`
		Metadata          map[string]string `json:"metadata"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Items) != 1 {
		http.Error(w, `{"message":"bad request"}`, http.StatusBadRequest)
		return
	}
	it := in.Items[0]
	l := f.remember(r.Header.Get("X-Idempotency-Key"), &Link{Provider: "mercadopago", ID: "pref-" + uuid.NewString(),
		Ref: in.ExternalReference, OrderID: in.Metadata["order_id"], Title: it.Title, Currency: it.CurrencyID,
		Amount: it.UnitPrice.String(), NotifyURL: in.NotificationURL, ReturnURL: in.BackURLs["success"]})
	writeJSON(w, map[string]any{"id": l.ID, "init_point": base(r) + "/pay/" + l.ID})
}

func (f *Fake) stripeCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || r.PostForm.Get("mode") != "payment" {
		http.Error(w, `{"error":{"message":"bad request"}}`, http.StatusBadRequest)
		return
	}
	p := r.PostForm
	l := f.remember(r.Header.Get("Idempotency-Key"), &Link{Provider: "stripe", ID: "cs_test_" + strings.ReplaceAll(uuid.NewString(), "-", ""),
		Ref: p.Get("client_reference_id"), OrderID: p.Get("metadata[order_id]"), Title: p.Get("line_items[0][price_data][product_data][name]"),
		Currency: p.Get("line_items[0][price_data][currency]"), Amount: p.Get("line_items[0][price_data][unit_amount]"),
		ReturnURL: p.Get("success_url")})
	writeJSON(w, map[string]any{"id": l.ID, "object": "checkout.session", "url": base(r) + "/pay/" + l.ID})
}

func (f *Fake) expire(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	l, ok := f.links[r.PathValue("id")]
	if ok {
		l.Expired = true
	}
	f.mu.Unlock()
	if !ok {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]any{"id": l.ID, "status": "expired"})
}

func (f *Fake) mpPayment(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	l, ok := f.payment[r.PathValue("id")]
	var c Link
	if ok {
		c = *l
	}
	f.mu.Unlock()
	if !ok {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		return
	}
	id, _ := strconv.ParseInt(c.PaymentID, 10, 64)
	writeJSON(w, map[string]any{"id": id, "status": "approved", "external_reference": c.Ref,
		"transaction_amount": json.Number(c.Amount), "currency_id": c.Currency})
}

var pageTmpl = template.Must(template.New("pay").Parse(`<!doctype html>
<html lang="es"><head><meta charset="utf-8"><title>Pago de prueba</title>
<style>body{font-family:system-ui,sans-serif;max-width:28rem;margin:4rem auto;padding:0 1rem}button{font-size:1rem;padding:.6rem 1.4rem}</style></head>
<body><p>{{if eq .Provider "stripe"}}Stripe{{else}}Mercado Pago{{end}} (prueba)</p>
<h1>{{.Title}}</h1><p>{{.Amount}} {{.Currency}}</p>
{{if .Paid}}<p>Pagado.</p>{{else if .Expired}}<p>Este enlace ya no sirve.</p>{{else}}
<form method="post"><button type="submit">Pagar</button></form>{{end}}</body></html>`))

func (f *Fake) page(w http.ResponseWriter, r *http.Request) {
	l, ok := f.Get(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTmpl.Execute(w, l)
}

func (f *Fake) pay(w http.ResponseWriter, r *http.Request) {
	l, err := f.Pay(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if l.ReturnURL != "" {
		http.Redirect(w, r, l.ReturnURL, http.StatusSeeOther)
		return
	}
	f.page(w, r)
}

// Pay pays a link as the customer would and sends the provider's signed notice; the error
// says when the link cannot be paid or the notice was not accepted.
func (f *Fake) Pay(id string) (Link, error) {
	f.mu.Lock()
	l, ok := f.links[id]
	if !ok || l.Expired || l.Paid {
		f.mu.Unlock()
		return Link{}, fmt.Errorf("paymentstest: link %q cannot be paid", id)
	}
	l.Paid = true
	l.PaymentID = strconv.FormatInt(time.Now().UnixNano()%1e12, 10)
	f.payment[l.PaymentID] = l
	c := *l
	hook := f.o.StripeWebhook
	f.mu.Unlock()
	if c.Provider == "stripe" {
		return c, f.sendStripe(c, hook)
	}
	return c, f.sendMP(c)
}

// MercadoPagoNotice is the request of a notice of Mercado Pago about a payment, signed with
// secret: tests send it as is or spoil it.
func MercadoPagoNotice(notifyURL, paymentID, secret string) (*http.Request, error) {
	u, err := url.Parse(notifyURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("data.id", paymentID)
	q.Set("type", "payment")
	u.RawQuery = q.Encode()
	body := fmt.Sprintf(`{"action":"payment.created","api_version":"v1","data":{"id":%q},"type":"payment"}`, paymentID)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, u.String(), strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	rid := uuid.NewString()
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-Id", rid)
	req.Header.Set("X-Signature", "ts="+ts+",v1="+payments.Sign(secret, "id:"+strings.ToLower(paymentID)+";request-id:"+rid+";ts:"+ts+";"))
	return req, nil
}

// StripeNotice is the request of a notice of Stripe that a checkout session ended, signed
// with secret.
func StripeNotice(hook string, l Link, paid bool, secret string) (*http.Request, error) {
	amount, _ := strconv.ParseInt(l.Amount, 10, 64)
	status := "unpaid"
	if paid {
		status = "paid"
	}
	body, err := json.Marshal(map[string]any{"id": "evt_" + strings.ReplaceAll(uuid.NewString(), "-", ""), "object": "event",
		"type": "checkout.session.completed", "data": map[string]any{"object": map[string]any{
			"id": l.ID, "object": "checkout.session", "payment_status": status, "client_reference_id": l.Ref,
			"amount_total": amount, "currency": l.Currency, "metadata": map[string]string{"order_id": l.OrderID},
		}}})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, hook, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Stripe-Signature", "t="+ts+",v1="+payments.Sign(secret, ts+"."+string(body)))
	return req, nil
}

func (f *Fake) sendMP(l Link) error {
	if l.NotifyURL == "" {
		return nil
	}
	req, err := MercadoPagoNotice(l.NotifyURL, l.PaymentID, f.o.MercadoPagoSecret)
	if err != nil {
		return err
	}
	return f.send(req)
}

func (f *Fake) sendStripe(l Link, hook string) error {
	if hook == "" {
		return fmt.Errorf("paymentstest: no address for Stripe's notices: set it on the fake's home page")
	}
	req, err := StripeNotice(hook, l, true, f.o.StripeSecret)
	if err != nil {
		return err
	}
	return f.send(req)
}

func (f *Fake) send(req *http.Request) error {
	res, err := f.o.Client.Do(req)
	if err != nil {
		return fmt.Errorf("paymentstest: notice not delivered: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode >= 300 {
		return fmt.Errorf("paymentstest: notice answered %d", res.StatusCode)
	}
	return nil
}

var homeTmpl = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="es"><head><meta charset="utf-8"><title>Pagos de prueba</title>
<style>body{font-family:system-ui,sans-serif;max-width:40rem;margin:3rem auto;padding:0 1rem}input{width:100%;padding:.4rem}</style></head>
<body><h1>Mercado Pago y Stripe de prueba</h1>
<p>Mercado Pago: token <code>{{.MP}}</code>, firma secreta <code>{{.MPSecret}}</code>.</p>
<p>Stripe: clave <code>{{.Stripe}}</code>, secreto de firma <code>{{.StripeSecret}}</code>.</p>
<form method="post"><label>Dirección de avisos de Stripe (cópiala de Omni)<br><input name="stripe_webhook" value="{{.Hook}}"></label>
<p><button type="submit">Guardar</button></p></form>
<h2>Enlaces</h2><ul>{{range .Links}}<li><a href="/pay/{{.ID}}">{{.Title}}</a> {{.Amount}} {{.Currency}}{{if .Paid}} (pagado){{else if .Expired}} (vencido){{end}}</li>{{end}}</ul>
</body></html>`))

func (f *Fake) home(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	o := f.o
	f.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = homeTmpl.Execute(w, map[string]any{"MP": o.MercadoPagoToken, "MPSecret": o.MercadoPagoSecret, "Stripe": o.StripeKey,
		"StripeSecret": o.StripeSecret, "Hook": o.StripeWebhook, "Links": f.Links()})
}

func (f *Fake) setHome(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	u := strings.TrimSpace(r.PostForm.Get("stripe_webhook"))
	if p, err := url.Parse(u); u != "" && (err != nil || (p.Scheme != "http" && p.Scheme != "https")) {
		http.Error(w, "bad address", http.StatusBadRequest)
		return
	}
	f.SetStripeWebhook(u)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
