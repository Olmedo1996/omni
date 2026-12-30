package paymentstest

import (
	"bytes"
	"context"
	"crypto/md5"  //nolint:gosec // Bancard's scheme
	"crypto/sha1" //nolint:gosec // Pagopar's scheme
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// The keys of the fake Bancard, Pagopar and dLocal Go (spec 0068).
const (
	BancardPublicKey  = "bancard-fake-public-key-00000000"
	BancardPrivateKey = "bancard-fake-private-key-000000000000000" //nolint:gosec // the fake's own key
	PagoparPublicKey  = "pagopar-fake-public-key-0000"
	PagoparPrivateKey = "pagopar-fake-private-key-0000" //nolint:gosec // the fake's own key
	DlocalGoAPIKey    = "dlocalgo-fake-api-key-0000"    //nolint:gosec // the fake's own key
	DlocalGoSecretKey = "dlocalgo-fake-secret-key-0000" //nolint:gosec // the fake's own key
)

func md5hex(s string) string {
	h := md5.Sum([]byte(s)) //nolint:gosec // Bancard's scheme
	return hex.EncodeToString(h[:])
}

func sha1hex(s string) string {
	h := sha1.Sum([]byte(s)) //nolint:gosec // Pagopar's scheme
	return hex.EncodeToString(h[:])
}

func (f *Fake) routesParaguay() {
	f.mux.HandleFunc("POST /vpos/api/0.3/single_buy", f.bancardCreate)
	f.mux.HandleFunc("POST /vpos/api/0.3/single_buy/confirmations", f.bancardConfirmation)
	f.mux.HandleFunc("GET /checkout/javascript/dist/bancard-checkout-4.0.0.js", bancardScript)
	f.mux.HandleFunc("GET /bancard/form/{process}", f.bancardForm)
	f.mux.HandleFunc("POST /bancard/form/{process}", f.bancardPay)
	f.mux.HandleFunc("POST /api/comercios/2.0/iniciar-transaccion", f.pagoparCreate)
	f.mux.HandleFunc("POST /api/pedidos/1.1/traer", f.pagoparLookup)
	f.mux.HandleFunc("GET /pagos/{hash}", f.page)
	f.mux.HandleFunc("POST /pagos/{hash}", f.pay)
	f.mux.HandleFunc("POST /v1/payments", f.dlocalAuth(f.dlocalCreate))
	f.mux.HandleFunc("GET /dlocalgo/pay/{id}", f.page)
	f.mux.HandleFunc("POST /dlocalgo/pay/{id}", f.pay)
}

// SetBancardConfirm sets where Bancard's confirmations go (the portal's "URL de confirmación").
func (f *Fake) SetBancardConfirm(u string) {
	f.mu.Lock()
	f.o.BancardConfirm = u
	f.mu.Unlock()
}

// SetPagoparNotify sets where Pagopar's notices go (its "URL de respuesta").
func (f *Fake) SetPagoparNotify(u string) {
	f.mu.Lock()
	f.o.PagoparNotify = u
	f.mu.Unlock()
}

// ByProcess returns a copy of a Bancard link by Bancard's process id.
func (f *Fake) ByProcess(process string) (Link, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, l := range f.links {
		if l.Provider == "bancard" && l.Process == process {
			return *l, true
		}
	}
	return Link{}, false
}

func bancardError(w http.ResponseWriter, status int, key string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "error", "messages": []map[string]string{{"key": key, "level": "error", "dsc": key}}})
}

type bancardRequest struct {
	PublicKey string `json:"public_key"`
	Operation struct {
		Token         string      `json:"token"`
		ShopProcessID json.Number `json:"shop_process_id"`
		Amount        string      `json:"amount"`
		Currency      string      `json:"currency"`
		Description   string      `json:"description"`
		ReturnURL     string      `json:"return_url"`
	} `json:"operation"`
}

func (f *Fake) bancardRead(w http.ResponseWriter, r *http.Request) (bancardRequest, bool) {
	var in bancardRequest
	d := json.NewDecoder(r.Body)
	d.UseNumber()
	if err := d.Decode(&in); err != nil {
		bancardError(w, http.StatusBadRequest, "InvalidJsonError")
		return in, false
	}
	if in.PublicKey != f.o.BancardPublic {
		bancardError(w, http.StatusUnauthorized, "InvalidPublicKeyError")
		return in, false
	}
	return in, true
}

func (f *Fake) bancardCreate(w http.ResponseWriter, r *http.Request) {
	in, ok := f.bancardRead(w, r)
	if !ok {
		return
	}
	op := in.Operation
	spid := op.ShopProcessID.String()
	if op.Token != md5hex(f.o.BancardPrivate+spid+op.Amount+op.Currency) {
		bancardError(w, http.StatusUnauthorized, "InvalidTokenError")
		return
	}
	if op.Currency != "PYG" || !strings.HasSuffix(op.Amount, ".00") || len([]rune(op.Description)) > 20 {
		bancardError(w, http.StatusBadRequest, "InvalidOperationError")
		return
	}
	f.mu.Lock()
	_, dup := f.links["bancard-"+spid]
	f.mu.Unlock()
	if dup {
		bancardError(w, http.StatusBadRequest, "ShopProcessIdAlreadyExistsError")
		return
	}
	l := f.remember("", &Link{Provider: "bancard", ID: "bancard-" + spid, Ref: spid, Title: op.Description, Currency: op.Currency,
		Amount: op.Amount, ReturnURL: op.ReturnURL, Process: strings.ReplaceAll(uuid.NewString(), "-", "")[:20]})
	writeJSON(w, map[string]any{"status": "success", "process_id": l.Process})
}

func (f *Fake) bancardConfirmation(w http.ResponseWriter, r *http.Request) {
	in, ok := f.bancardRead(w, r)
	if !ok {
		return
	}
	spid := in.Operation.ShopProcessID.String()
	if in.Operation.Token != md5hex(f.o.BancardPrivate+spid+"get_confirmation") {
		bancardError(w, http.StatusUnauthorized, "InvalidTokenError")
		return
	}
	l, ok := f.Get("bancard-" + spid)
	if !ok || !l.Paid {
		bancardError(w, http.StatusNotFound, "PaymentNotFoundError")
		return
	}
	writeJSON(w, map[string]any{"status": "success", "confirmation": bancardOperation(l, f.o.BancardPrivate, true)})
}

func bancardOperation(l Link, private string, approved bool) map[string]any {
	resp, code := "N", "05"
	if approved {
		resp, code = "S", "00"
	}
	return map[string]any{"token": md5hex(private + l.Ref + "confirm" + l.Amount + l.Currency), "shop_process_id": json.Number(l.Ref),
		"response": resp, "response_details": "Procesado", "amount": l.Amount, "currency": l.Currency,
		"authorization_number": "123456", "ticket_number": "123456789123456", "response_code": code,
		"response_description": "Transaccion aprobada", "extended_response_description": nil,
		"security_information": map[string]any{"card_source": "L", "customer_ip": "127.0.0.1", "card_country": "PARAGUAY", "risk_index": 0}}
}

// bancardScript stands in for Bancard's checkout script: createForm puts the fake's form in
// an iframe, as Bancard's does.
func bancardScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = fmt.Fprintf(w, `window.Bancard={Checkout:{createForm:function(id,process){var f=document.createElement("iframe");`+
		`f.src=%q+"/bancard/form/"+encodeURIComponent(process);f.style.width="100%%";f.style.height="30rem";f.style.border="0";`+
		`document.getElementById(id).appendChild(f);}}};`, base(r))
}

func (f *Fake) bancardForm(w http.ResponseWriter, r *http.Request) {
	l, ok := f.ByProcess(r.PathValue("process"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTmpl.Execute(w, l)
}

func (f *Fake) bancardPay(w http.ResponseWriter, r *http.Request) {
	l, ok := f.ByProcess(r.PathValue("process"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	r.SetPathValue("id", l.ID)
	f.pay(w, r)
}

// BancardConfirm is the request of Bancard's confirmation of a link, signed with private.
func BancardConfirm(hook string, l Link, approved bool, private string) (*http.Request, error) {
	body, err := json.Marshal(map[string]any{"operation": bancardOperation(l, private, approved)})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, hook, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

type pagoparRequest struct {
	Token        string `json:"token"`
	PublicKey    string `json:"public_key"`
	MontoTotal   int64  `json:"monto_total"`
	IDPedido     string `json:"id_pedido_comercio"`
	Descripcion  string `json:"descripcion_resumen"`
	FechaMaxima  string `json:"fecha_maxima_pago"`
	TipoPedido   string `json:"tipo_pedido"`
	ComprasItems []struct {
		Nombre      string `json:"nombre"`
		Cantidad    int    `json:"cantidad"`
		PrecioTotal int64  `json:"precio_total"`
		PublicKey   string `json:"public_key"`
		Categoria   string `json:"categoria"`
	} `json:"compras_items"`
	Comprador struct {
		Nombre string `json:"nombre"`
		Email  string `json:"email"`
	} `json:"comprador"`
}

func pagoparNo(w http.ResponseWriter, msg string) {
	writeJSON(w, map[string]any{"respuesta": false, "resultado": msg})
}

func (f *Fake) pagoparCreate(w http.ResponseWriter, r *http.Request) {
	var in pagoparRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		pagoparNo(w, "JSON inválido")
		return
	}
	if in.PublicKey != f.o.PagoparPublic || in.Token != sha1hex(f.o.PagoparPrivate+in.IDPedido+strconv.FormatInt(in.MontoTotal, 10)) {
		pagoparNo(w, "Token no coincide.")
		return
	}
	var sum int64
	for _, it := range in.ComprasItems {
		sum += it.PrecioTotal
		if it.PublicKey != f.o.PagoparPublic || it.Categoria == "" || it.Cantidad < 1 {
			pagoparNo(w, "Ítem inválido.")
			return
		}
	}
	if sum != in.MontoTotal || in.Comprador.Nombre == "" || in.Comprador.Email == "" || in.TipoPedido != "VENTA-COMERCIO" || in.FechaMaxima == "" {
		pagoparNo(w, "Datos del pedido inválidos.")
		return
	}
	hash := sha1hex(uuid.NewString()) + sha1hex(in.IDPedido)[:24]
	f.mu.Lock()
	for _, l := range f.links {
		if l.Provider == "pagopar" && l.Ref == in.IDPedido {
			f.mu.Unlock()
			pagoparNo(w, "El id de pedido ya existe.")
			return
		}
	}
	f.mu.Unlock()
	l := f.remember("", &Link{Provider: "pagopar", ID: hash, Ref: in.IDPedido, Title: in.Descripcion, Currency: "PYG",
		Amount: strconv.FormatInt(in.MontoTotal, 10)})
	writeJSON(w, map[string]any{"respuesta": true, "resultado": []map[string]string{{"data": l.ID, "pedido": strconv.Itoa(f.Creates())}}})
}

func pagoparItem(l Link, private string) map[string]any {
	var fecha any
	if l.Paid {
		fecha = "2026-12-30 10:00:00"
	}
	return map[string]any{"pagado": l.Paid, "numero_comprobante_interno": "8230473", "ultimo_mensaje_error": nil,
		"forma_pago": "Tarjetas de crédito/débito", "fecha_pago": fecha, "monto": l.Amount + ".00", "fecha_maxima_pago": "2027-01-06 10:00:00",
		"hash_pedido": l.ID, "numero_pedido": "1746", "cancelado": false, "forma_pago_identificador": "1",
		"token": sha1hex(private + l.ID)}
}

func (f *Fake) pagoparLookup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Hash         string `json:"hash_pedido"`
		Token        string `json:"token"`
		TokenPublico string `json:"token_publico"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		pagoparNo(w, "JSON inválido")
		return
	}
	if in.TokenPublico != f.o.PagoparPublic || in.Token != sha1hex(f.o.PagoparPrivate+"CONSULTA") {
		pagoparNo(w, "Token no coincide.")
		return
	}
	l, ok := f.Get(in.Hash)
	if !ok || l.Provider != "pagopar" {
		pagoparNo(w, "No existe el pedido.")
		return
	}
	writeJSON(w, map[string]any{"respuesta": true, "resultado": []map[string]any{pagoparItem(l, f.o.PagoparPrivate)}})
}

// PagoparNotice is the request of Pagopar's notice of a link, signed with private.
func PagoparNotice(hook string, l Link, private string) (*http.Request, error) {
	body, err := json.Marshal(map[string]any{"respuesta": true, "resultado": []map[string]any{pagoparItem(l, private)}})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, hook, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func (f *Fake) dlocalAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+f.o.DlocalGoKey+":"+f.o.DlocalGoSecret {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":401,"message":"Invalid credentials"}`))
			return
		}
		h(w, r)
	}
}

func (f *Fake) dlocalIsCaller(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Authorization"), ":")
}

func (f *Fake) dlocalCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Amount          json.Number `json:"amount"`
		Currency        string      `json:"currency"`
		Country         string      `json:"country"`
		OrderID         string      `json:"order_id"`
		Description     string      `json:"description"`
		NotificationURL string      `json:"notification_url"`
		SuccessURL      string      `json:"success_url"`
	}
	d := json.NewDecoder(r.Body)
	d.UseNumber()
	if err := d.Decode(&in); err != nil || in.Country == "" || in.Currency == "" || in.Amount == "" {
		http.Error(w, `{"code":400,"message":"bad request"}`, http.StatusBadRequest)
		return
	}
	l := f.remember("", &Link{Provider: "dlocalgo", ID: "DP-" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:12]),
		Ref: in.OrderID, Title: in.Description, Currency: in.Currency, Amount: in.Amount.String(), NotifyURL: in.NotificationURL,
		ReturnURL: in.SuccessURL})
	writeJSON(w, dlocalPayment(*l, base(r)))
}

func dlocalPayment(l Link, base string) map[string]any {
	status := "PENDING"
	if l.Paid {
		status = "PAID"
	} else if l.Expired {
		status = "EXPIRED"
	}
	return map[string]any{"id": l.ID, "amount": json.Number(l.Amount), "currency": l.Currency, "country": "PY", "status": status,
		"order_id": l.Ref, "redirect_url": base + "/dlocalgo/pay/" + l.ID, "notification_url": l.NotifyURL}
}

func (f *Fake) dlocalGet(w http.ResponseWriter, r *http.Request) {
	l, ok := f.Get(r.PathValue("id"))
	if !ok || l.Provider != "dlocalgo" {
		http.Error(w, `{"code":404,"message":"Payment not found"}`, http.StatusNotFound)
		return
	}
	writeJSON(w, dlocalPayment(l, base(r)))
}

// DlocalGoNotice is the request of dLocal Go's notice about a payment.
func DlocalGoNotice(notifyURL, paymentID string) (*http.Request, error) {
	body, _ := json.Marshal(map[string]string{"payment_id": paymentID})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, notifyURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

var homeParaguayTmpl = template.Must(template.New("py").Parse(`<h2>Bancard, Pagopar y dLocal Go</h2>
<p>Bancard: clave pública <code>{{.BancardPublic}}</code>, clave privada <code>{{.BancardPrivate}}</code>.</p>
<p>Pagopar: clave pública <code>{{.PagoparPublic}}</code>, clave privada <code>{{.PagoparPrivate}}</code>.</p>
<p>dLocal Go: API key <code>{{.DlocalGoKey}}</code>, secret key <code>{{.DlocalGoSecret}}</code>.</p>`))
