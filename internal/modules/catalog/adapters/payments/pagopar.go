package payments

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Pagopar signs with SHA-1; omni only follows it
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
)

// Pagopar (spec 0068): the private key signs every request with a SHA-1 token, the customer
// pays at https://www.pagopar.com/pagos/<hash>, and Pagopar notifies the address the company
// sets in Pagopar ("URL de respuesta"). For Pagopar, the account's Secret is the private key
// and WebhookSecret the public key.

// pagoparCategory is the general category of Pagopar's own example.
const pagoparCategory = "909"

// pagoparCity is the city omni sends: "1" when there is no courier delivery.
const pagoparCity = "1"

var pagoparHash = regexp.MustCompile(`^[A-Za-z0-9]{1,128}$`)

// asuncion is Paraguay's time, in which Pagopar reads the last date to pay.
var asuncion = func() *time.Location {
	if l, err := time.LoadLocation("America/Asuncion"); err == nil {
		return l
	}
	return time.FixedZone("PYT", -3*3600)
}()

func pagoparToken(parts ...string) string {
	h := sha1.Sum([]byte(strings.Join(parts, ""))) //nolint:gosec // Pagopar's scheme
	return hex.EncodeToString(h[:])
}

type pagoparAnswer struct {
	Respuesta bool            `json:"respuesta"`
	Resultado json.RawMessage `json:"resultado"`
}

// pagoparPost sends body and reads Pagopar's answer, also on an error status.
func (g *Gateway) pagoparPost(ctx context.Context, path string, body any) (pagoparAnswer, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return pagoparAnswer{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.PagoparBase+path, bytes.NewReader(b))
	if err != nil {
		return pagoparAnswer{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := g.HTTP.Do(req)
	if err != nil {
		return pagoparAnswer{}, fmt.Errorf("%w: %s", domain.ErrProviderUnavailable, req.URL.Host)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil || res.StatusCode >= 500 {
		return pagoparAnswer{}, fmt.Errorf("%w: status %d", domain.ErrProviderUnavailable, res.StatusCode)
	}
	var out pagoparAnswer
	if err := json.Unmarshal(raw, &out); err != nil {
		return pagoparAnswer{}, fmt.Errorf("%w: unreadable answer", domain.ErrProviderUnavailable)
	}
	return out, nil
}

// message is Pagopar's text when resultado is one.
func (a pagoparAnswer) message() string {
	var s string
	_ = json.Unmarshal(a.Resultado, &s)
	return s
}

// pagoparOrder is the state of a payment as Pagopar's notice and its lookup give it.
type pagoparOrder struct {
	Pagado     bool        `json:"pagado"`
	Cancelado  bool        `json:"cancelado"`
	HashPedido string      `json:"hash_pedido"`
	Monto      json.Number `json:"monto"`
	Token      string      `json:"token"`
}

// pagoparLookup reads a payment with the company's keys ("traer").
func (g *Gateway) pagoparLookup(ctx context.Context, a app.Account, hash string) (pagoparAnswer, error) {
	return g.pagoparPost(ctx, "/api/pedidos/1.1/traer", map[string]string{
		"hash_pedido": hash, "token": pagoparToken(a.Secret, "CONSULTA"), "token_publico": a.WebhookSecret,
	})
}

// pagoparCheck looks up a payment that does not exist: with bad keys Pagopar answers that the
// token does not match.
func (g *Gateway) pagoparCheck(ctx context.Context, a app.Account) error {
	ans, err := g.pagoparLookup(ctx, a, "0")
	if err != nil {
		return err
	}
	if !ans.Respuesta && strings.Contains(strings.ToLower(ans.message()), "token") {
		return fmt.Errorf("%w: token", domain.ErrProviderRejected)
	}
	return nil
}

type pagoparItem struct {
	Ciudad      string `json:"ciudad"`
	Nombre      string `json:"nombre"`
	Cantidad    int    `json:"cantidad"`
	Categoria   string `json:"categoria"`
	PublicKey   string `json:"public_key"`
	URLImagen   string `json:"url_imagen"`
	Descripcion string `json:"descripcion"`
	IDProducto  int    `json:"id_producto"`
	PrecioTotal int64  `json:"precio_total"`
	VendTel     string `json:"vendedor_telefono"`
	VendDir     string `json:"vendedor_direccion"`
	VendDirRef  string `json:"vendedor_direccion_referencia"`
	VendCoord   string `json:"vendedor_direccion_coordenadas"`
}

func (g *Gateway) pagoparCreate(ctx context.Context, a app.Account, c domain.Checkout) (domain.Link, error) {
	if !strings.EqualFold(c.Currency, "PYG") {
		return domain.Link{}, domain.ErrProviderCurrency
	}
	if c.Buyer.Email == "" {
		return domain.Link{}, domain.ErrProviderNeedsEmail
	}
	if c.Process <= 0 {
		return domain.Link{}, domain.ErrProviderUnavailable
	}
	id := strconv.FormatInt(c.Process, 10)
	total := strconv.FormatInt(c.TotalMinor, 10)
	name := c.Buyer.Name
	if name == "" {
		name = c.Buyer.Email
	}
	items := make([]pagoparItem, len(c.Lines))
	for i, l := range c.Lines {
		items[i] = pagoparItem{Ciudad: pagoparCity, Nombre: l.Name, Cantidad: l.Quantity, Categoria: pagoparCategory,
			PublicKey: a.WebhookSecret, Descripcion: l.Name, IDProducto: i + 1, PrecioTotal: l.AmountMinor}
	}
	body := map[string]any{
		"token": pagoparToken(a.Secret, id, total), "public_key": a.WebhookSecret, "monto_total": c.TotalMinor,
		"tipo_pedido": "VENTA-COMERCIO", "id_pedido_comercio": id, "descripcion_resumen": c.Title,
		"fecha_maxima_pago": c.PayBy.In(asuncion).Format("2006-01-02 15:04:05"),
		"comprador": map[string]any{
			"nombre": name, "email": c.Buyer.Email, "telefono": c.Buyer.Phone, "ciudad": pagoparCity,
			"tipo_documento": "CI", "documento": "", "ruc": "", "razon_social": name,
			"direccion": "", "coordenadas": "", "direccion_referencia": nil,
		},
		"compras_items": items,
	}
	ans, err := g.pagoparPost(ctx, "/api/comercios/2.0/iniciar-transaccion", body)
	if err != nil {
		return domain.Link{}, err
	}
	var res []struct {
		Data string `json:"data"`
	}
	if !ans.Respuesta || json.Unmarshal(ans.Resultado, &res) != nil || len(res) == 0 || !pagoparHash.MatchString(res[0].Data) {
		return domain.Link{}, fmt.Errorf("%w: pagopar", domain.ErrProviderRejected)
	}
	u := g.PagoparCheckout + "/pagos/" + res[0].Data
	if !g.linkOK(u, g.fake[domain.ProviderPagopar]) {
		return domain.Link{}, domain.ErrProviderUnavailable
	}
	return domain.Link{ID: res[0].Data, URL: u}, nil
}

// pagoparNotice verifies a notice of Pagopar, whose token is sha1(private key + hash), and
// then reads the payment with the company's keys, which is what omni believes. Pagopar wants
// back the "resultado" it sent.
func (g *Gateway) pagoparNotice(ctx context.Context, a app.Account, r app.NoticeRequest) (domain.Notice, bool, domain.Ack, error) {
	var body struct {
		Resultado json.RawMessage `json:"resultado"`
		Result    json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		return domain.Notice{}, false, nil, app.ErrBadSignature
	}
	raw := body.Resultado
	if len(raw) == 0 {
		raw = body.Result
	}
	var items []pagoparOrder
	if json.Unmarshal(raw, &items) != nil || len(items) == 0 || !pagoparHash.MatchString(items[0].HashPedido) {
		return domain.Notice{}, false, nil, app.ErrBadSignature
	}
	hash := items[0].HashPedido
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(items[0].Token)), []byte(pagoparToken(a.Secret, hash))) != 1 {
		return domain.Notice{}, false, nil, app.ErrBadSignature
	}
	ack := domain.Ack(raw)
	ans, err := g.pagoparLookup(ctx, a, hash)
	if err != nil {
		return domain.Notice{}, false, nil, err
	}
	var got []pagoparOrder
	if !ans.Respuesta || json.Unmarshal(ans.Resultado, &got) != nil || len(got) == 0 {
		return domain.Notice{}, false, ack, nil // Pagopar does not know it: nothing to do
	}
	amount, ok := domain.MinorUnits(got[0].Monto.String(), "PYG")
	if !ok {
		amount = -1
	}
	return domain.Notice{PaymentID: hash, LinkID: hash, Paid: got[0].Pagado && !got[0].Cancelado,
		Currency: "PYG", AmountMinor: amount}, true, ack, nil
}
