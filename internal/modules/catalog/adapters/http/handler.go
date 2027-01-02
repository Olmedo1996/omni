package http

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Server implements the routes of the contract with the use cases.
type Server struct{ uc *app.Service }

// NewServer builds the server.
func NewServer(uc *app.Service) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

var errCursor = errors.New("catalog: invalid cursor")

// ToHTTP maps the module's errors to problems.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	var pe *app.ProblemError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, 0, len(ve.Fields))
		for _, f := range ve.Fields {
			fields = append(fields, httpx.FieldError{Field: f.Field, Code: f.Code})
		}
		return httpx.Validation(fields...)
	case errors.As(err, &pe):
		return httpx.NewError(http.StatusUnprocessableEntity, pe.Code, "The order could not be sent in this conversation.")
	case errors.Is(err, errCursor):
		return httpx.NewError(http.StatusUnprocessableEntity, "invalid_cursor", "The cursor is not of this list.")
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrForbidden, http.StatusForbidden, httpx.CodeForbidden, ""},
		{domain.ErrVersionConflict, http.StatusConflict, "version_conflict", "It changed since you read it."},
		{domain.ErrSKUTaken, http.StatusConflict, "sku_taken", "Another product has this code."},
		{domain.ErrOrderClosed, http.StatusConflict, "order_closed", "The order is paid or cancelled, or cannot change now."},
		{domain.ErrTooManyProducts, http.StatusUnprocessableEntity, "too_many_products", "A company has at most 5000 products."},
		{domain.ErrEmptyOrder, http.StatusUnprocessableEntity, "empty_order", "An order needs at least one line."},
		{domain.ErrInvalidTotal, http.StatusUnprocessableEntity, "invalid_total", "The total must be above zero."},
		{domain.ErrProductInactive, http.StatusUnprocessableEntity, "product_inactive", "A product of the order is inactive or gone."},
		{domain.ErrNoPlaceholder, http.StatusUnprocessableEntity, "no_link_placeholder", "The message needs {{link}} where the payment link goes."},
		{domain.ErrProviderNotConnected, http.StatusUnprocessableEntity, "provider_not_connected", "Connect the payment provider in the catalog settings first."},
		{domain.ErrProviderRejected, http.StatusUnprocessableEntity, "provider_rejected", "The payment provider refused the key or the request."},
		{domain.ErrProviderUnavailable, http.StatusServiceUnavailable, "provider_unavailable", "The payment provider did not answer. Try again in a moment."},
		{domain.ErrProviderCurrency, http.StatusUnprocessableEntity, "provider_currency", "The payment provider does not charge in the company's currency."},
		{domain.ErrProviderNeedsEmail, http.StatusUnprocessableEntity, "provider_needs_email", "The payment provider needs the contact's email."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func settingsOut(s app.Settings) CatalogSettings {
	ps := make([]CatalogSettingsPaymentProviders, 0, len(s.Providers))
	for _, p := range s.Providers {
		ps = append(ps, CatalogSettingsPaymentProviders(p))
	}
	hours := s.LinkHours
	return CatalogSettings{Currency: s.Currency, Version: s.Version, LinkHours: &hours, PaymentProviders: &ps}
}

func productOut(p domain.Product) Product {
	return Product{Id: p.ID, Name: p.Name, Sku: p.SKU, Description: p.Description, PriceMinor: p.PriceMinor, Active: p.Active,
		Version: p.Version, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

func productIn(name string, sku, description *string, price int64, active *bool) domain.ProductFields {
	f := domain.ProductFields{Name: name, SKU: sku, PriceMinor: price, Active: true}
	if description != nil {
		f.Description = *description
	}
	if active != nil {
		f.Active = *active
	}
	return f
}

func orderOut(o domain.Order) Order {
	lines := make([]OrderLine, 0, len(o.Lines))
	for _, l := range o.Lines {
		lines = append(lines, OrderLine{Kind: OrderLineKind(l.Kind), ProductId: l.ProductID, Name: l.Name, Sku: l.SKU,
			UnitMinor: l.UnitMinor, Quantity: l.Quantity, AmountMinor: l.AmountMinor})
	}
	return Order{
		Id: o.ID, ConversationId: o.ConversationID, ContactId: o.ContactID, Number: o.Number, Status: OrderStatus(o.Status),
		Currency: o.Currency, TotalMinor: o.TotalMinor, Payment: OrderPayment{Method: OrderPaymentMethod(o.Payment.Method), Url: o.Payment.URL},
		MessageId: o.MessageID, SentAt: o.SentAt, PaidAt: o.PaidAt, PaidBy: o.PaidBy, PaidNote: o.PaidNote, CancelledAt: o.CancelledAt, ExpiresAt: o.ExpiresAt,
		CreatedBy: o.CreatedBy, Lines: lines, Version: o.Version, CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt,
	}
}

func ordersOut(os []domain.Order) OrderList {
	out := OrderList{Items: make([]Order, 0, len(os))}
	for _, o := range os {
		out.Items = append(out.Items, orderOut(o))
	}
	return out
}

func orderIn(lines []OrderLineInput, p OrderPayment) app.OrderInput {
	in := app.OrderInput{Payment: domain.Payment{Method: domain.PaymentMethod(p.Method), URL: p.Url}}
	for _, l := range lines {
		li := domain.LineInput{Kind: domain.LineKind(l.Kind)}
		if l.ProductId != nil {
			li.ProductID = *l.ProductId
		}
		if l.Quantity != nil {
			li.Quantity = *l.Quantity
		}
		if l.Label != nil {
			li.Label = *l.Label
		}
		if l.AmountMinor != nil {
			li.AmountMinor = *l.AmountMinor
		}
		in.Lines = append(in.Lines, li)
	}
	return in
}

type cursor struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

func cursorOut(c app.ProductCursor) string {
	b, _ := json.Marshal(cursor{Name: c.Name, ID: c.ID})
	return base64.RawURLEncoding.EncodeToString(b)
}

func cursorIn(s string) (*app.ProductCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, errCursor
	}
	var c cursor
	if err := json.Unmarshal(raw, &c); err != nil || c.ID == uuid.Nil {
		return nil, errCursor
	}
	return &app.ProductCursor{Name: c.Name, ID: c.ID}, nil
}

// GetCatalogSettings implements StrictServerInterface.
func (s *Server) GetCatalogSettings(ctx context.Context, _ GetCatalogSettingsRequestObject) (GetCatalogSettingsResponseObject, error) {
	st, err := s.uc.GetSettings(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetCatalogSettings200JSONResponse(settingsOut(st)), nil
}

// PutCatalogSettings implements StrictServerInterface.
func (s *Server) PutCatalogSettings(ctx context.Context, req PutCatalogSettingsRequestObject) (PutCatalogSettingsResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	st, err := s.uc.SaveSettings(ctx, req.Body.Currency, req.Body.LinkHours, req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PutCatalogSettings200JSONResponse(settingsOut(st)), nil
}

// ListProducts implements StrictServerInterface.
func (s *Server) ListProducts(ctx context.Context, req ListProductsRequestObject) (ListProductsResponseObject, error) {
	f := app.ProductFilter{Active: req.Params.Active, Limit: 50}
	if req.Params.Q != nil {
		f.Q = *req.Params.Q
	}
	if req.Params.Limit != nil {
		f.Limit = *req.Params.Limit
	}
	if req.Params.Cursor != nil && *req.Params.Cursor != "" {
		c, err := cursorIn(*req.Params.Cursor)
		if err != nil {
			return nil, ToHTTP(err)
		}
		f.After = c
	}
	ps, err := s.uc.Products(ctx, f)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ProductPage{Items: make([]Product, 0, len(ps))}
	for _, p := range ps {
		out.Items = append(out.Items, productOut(p))
	}
	if len(ps) == f.Limit && len(ps) > 0 {
		last := ps[len(ps)-1]
		c := cursorOut(app.ProductCursor{Name: lower(last.Name), ID: last.ID})
		out.NextCursor = &c
	}
	return ListProducts200JSONResponse(out), nil
}

// CreateProduct implements StrictServerInterface.
func (s *Server) CreateProduct(ctx context.Context, req CreateProductRequestObject) (CreateProductResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	b := req.Body
	p, err := s.uc.CreateProduct(ctx, productIn(b.Name, b.Sku, b.Description, b.PriceMinor, b.Active))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateProduct201JSONResponse(productOut(p)), nil
}

// UpdateProduct implements StrictServerInterface.
func (s *Server) UpdateProduct(ctx context.Context, req UpdateProductRequestObject) (UpdateProductResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	b := req.Body
	p, err := s.uc.UpdateProduct(ctx, req.Id, productIn(b.Name, b.Sku, b.Description, b.PriceMinor, b.Active), b.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateProduct200JSONResponse(productOut(p)), nil
}

// DeleteProduct implements StrictServerInterface.
func (s *Server) DeleteProduct(ctx context.Context, req DeleteProductRequestObject) (DeleteProductResponseObject, error) {
	if err := s.uc.DeleteProduct(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteProduct204Response{}, nil
}

// ListConversationOrders implements StrictServerInterface.
func (s *Server) ListConversationOrders(ctx context.Context, req ListConversationOrdersRequestObject) (ListConversationOrdersResponseObject, error) {
	os, err := s.uc.ConversationOrders(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ListConversationOrders200JSONResponse(ordersOut(os)), nil
}

// CreateOrder implements StrictServerInterface.
func (s *Server) CreateOrder(ctx context.Context, req CreateOrderRequestObject) (CreateOrderResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	o, err := s.uc.CreateOrder(ctx, req.Id, orderIn(req.Body.Lines, req.Body.Payment))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateOrder201JSONResponse(orderOut(o)), nil
}

// ListContactOrders implements StrictServerInterface.
func (s *Server) ListContactOrders(ctx context.Context, req ListContactOrdersRequestObject) (ListContactOrdersResponseObject, error) {
	os, err := s.uc.ContactOrders(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ListContactOrders200JSONResponse(ordersOut(os)), nil
}

// GetOrder implements StrictServerInterface.
func (s *Server) GetOrder(ctx context.Context, req GetOrderRequestObject) (GetOrderResponseObject, error) {
	o, err := s.uc.GetOrder(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetOrder200JSONResponse(orderOut(o)), nil
}

// UpdateOrder implements StrictServerInterface.
func (s *Server) UpdateOrder(ctx context.Context, req UpdateOrderRequestObject) (UpdateOrderResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	o, err := s.uc.UpdateOrder(ctx, req.Id, orderIn(req.Body.Lines, req.Body.Payment), req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateOrder200JSONResponse(orderOut(o)), nil
}

// SendOrder implements StrictServerInterface.
func (s *Server) SendOrder(ctx context.Context, req SendOrderRequestObject) (SendOrderResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	o, err := s.uc.SendOrder(ctx, req.Id, req.Body.Text, req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SendOrder200JSONResponse(orderOut(o)), nil
}

// CancelOrder implements StrictServerInterface.
func (s *Server) CancelOrder(ctx context.Context, req CancelOrderRequestObject) (CancelOrderResponseObject, error) {
	o, err := s.uc.CancelOrder(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CancelOrder200JSONResponse(orderOut(o)), nil
}

// MarkOrderPaid implements StrictServerInterface.
func (s *Server) MarkOrderPaid(ctx context.Context, req MarkOrderPaidRequestObject) (MarkOrderPaidResponseObject, error) {
	var note *string
	if req.Body != nil {
		note = req.Body.Note
	}
	o, err := s.uc.MarkPaid(ctx, req.Id, note)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return MarkOrderPaid200JSONResponse(orderOut(o)), nil
}

// lower is the key the list orders by (lower(name) in PostgreSQL).
func lower(s string) string { return strings.ToLower(s) }

func providerOut(v app.ProviderView) PaymentProvider {
	test := v.Settings.TestMode
	out := PaymentProvider{Provider: PaymentProviderProvider(v.Provider), Connected: v.Connected, Enabled: v.Settings.Enabled,
		TestMode: &test, Version: v.Settings.Version}
	if v.Connected {
		hint, at := v.Settings.Hint, v.Settings.UpdatedAt
		out.Hint, out.UpdatedAt = &hint, &at
		if v.WebhookURL != "" {
			u := v.WebhookURL
			out.WebhookUrl = &u
		}
	}
	return out
}

// ListPaymentProviders implements StrictServerInterface.
func (s *Server) ListPaymentProviders(ctx context.Context, _ ListPaymentProvidersRequestObject) (ListPaymentProvidersResponseObject, error) {
	vs, err := s.uc.PaymentProviders(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := PaymentProviderList{Items: make([]PaymentProvider, 0, len(vs))}
	for _, v := range vs {
		out.Items = append(out.Items, providerOut(v))
	}
	return ListPaymentProviders200JSONResponse(out), nil
}

// PutPaymentProvider implements StrictServerInterface.
func (s *Server) PutPaymentProvider(ctx context.Context, req PutPaymentProviderRequestObject) (PutPaymentProviderResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	in := app.ProviderInput{Enabled: req.Body.Enabled}
	if req.Body.TestMode != nil {
		in.TestMode = *req.Body.TestMode
	}
	if req.Body.Secret != nil {
		in.Keys.Secret = *req.Body.Secret
	}
	if req.Body.WebhookSecret != nil {
		in.Keys.WebhookSecret = *req.Body.WebhookSecret
	}
	v, err := s.uc.SavePaymentProvider(ctx, domain.Provider(req.Provider), in, req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PutPaymentProvider200JSONResponse(providerOut(v)), nil
}

// DeletePaymentProvider implements StrictServerInterface.
func (s *Server) DeletePaymentProvider(ctx context.Context, req DeletePaymentProviderRequestObject) (DeletePaymentProviderResponseObject, error) {
	if err := s.uc.DeletePaymentProvider(ctx, domain.Provider(req.Provider), req.Params.Version); err != nil {
		return nil, ToHTTP(err)
	}
	return DeletePaymentProvider204Response{}, nil
}
