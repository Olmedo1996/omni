package isolation

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// catalogModule registers the operations and tables of spec 0067 part 1 (catalog and orders).
// A foreign product in an order's lines reads as one that cannot be sold (422); the orders of
// a foreign contact are an empty list, like a missing one.
func catalogModule() Module {
	product := Ref(func(c Company) uuid.UUID { return c.ProductID })
	spare := Ref(func(c Company) uuid.UUID { return c.SpareProductID })
	draft := Ref(func(c Company) uuid.UUID { return c.DraftOrderID })
	sent := Ref(func(c Company) uuid.UUID { return c.SentOrderID })
	contact := Ref(func(c Company) uuid.UUID { return c.ContactID })
	conversation := Ref(func(c Company) uuid.UUID { return c.ConversationID })
	inactive := Rejection{Status: http.StatusUnprocessableEntity, Code: "product_inactive"}
	lines := func(c Company) []map[string]any {
		return []map[string]any{{"kind": "product", "product_id": c.ProductID.String(), "quantity": 2},
			{"kind": "shipping", "label": c.Mark + " envío", "amount_minor": 1500}}
	}
	return Module{
		Name: "catalog",
		Seed: seedCatalog,
		Operations: []Operation{
			{ID: "getCatalogSettings", Class: Tenant},
			{ID: "putCatalogSettings", Class: Tenant, Body: func(Company) map[string]any {
				return map[string]any{"currency": "USD", "version": 1}
			}},
			{ID: "listProducts", Class: Tenant, Plain: map[string]string{"q": "", "active": "true", "cursor": "", "limit": "10"}},
			{ID: "createProduct", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"name": c.Mark + " gorra", "sku": c.Mark + "-GOR", "price_minor": 5000}
			}},
			{ID: "updateProduct", Class: Tenant, PathIDs: map[string]Ref{"id": product}, Body: func(c Company) map[string]any {
				return map[string]any{"name": c.Mark + " remera roja", "price_minor": 12000, "active": true, "version": 1}
			}},
			{ID: "deleteProduct", Class: Tenant, PathIDs: map[string]Ref{"id": spare}},
			{ID: "listConversationOrders", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}},
			{ID: "createOrder", Class: Tenant, PathIDs: map[string]Ref{"id": conversation},
				BodyIDs: map[string]Ref{"lines[].product_id": product}, Rejections: map[string]Rejection{"lines[].product_id": inactive},
				Body: func(c Company) map[string]any {
					return map[string]any{"lines": lines(c), "payment": map[string]any{"method": "link", "url": "https://pago.example.com/" + c.Mark}}
				}},
			{ID: "listContactOrders", Class: Tenant, PathIDs: map[string]Ref{"id": contact}, Rejections: map[string]Rejection{"id": {Status: http.StatusOK}}},
			{ID: "getOrder", Class: Tenant, PathIDs: map[string]Ref{"id": sent}},
			{ID: "updateOrder", Class: Tenant, PathIDs: map[string]Ref{"id": draft},
				BodyIDs: map[string]Ref{"lines[].product_id": product}, Rejections: map[string]Rejection{"lines[].product_id": inactive},
				Body: func(c Company) map[string]any {
					return map[string]any{"lines": lines(c), "payment": map[string]any{"method": "none"}, "version": 1}
				}},
			{ID: "sendOrder", Class: Tenant, PathIDs: map[string]Ref{"id": draft}, Body: func(c Company) map[string]any {
				return map[string]any{"text": "Pedido #1 " + c.Mark, "version": 1}
			}},
			{ID: "cancelOrder", Class: Tenant, PathIDs: map[string]Ref{"id": draft}},
			{ID: "markOrderPaid", Class: Tenant, PathIDs: map[string]Ref{"id": sent}, Body: func(c Company) map[string]any {
				return map[string]any{"note": c.Mark + " comprobante"}
			}},
		},
	}
}

// seedCatalog gives the company its settings, a product with a code, a spare product, a draft
// order of its conversation and a sent one, each with its lines.
func seedCatalog(e *testkit.Env, c *Company) {
	c.ProductID, c.SpareProductID, c.DraftOrderID, c.SentOrderID = id.New(), id.New(), id.New(), id.New()
	e.Exec(`INSERT INTO catalog_settings (tenant_id, currency, next_number, updated_by) VALUES ($1, 'ARS', 3, $2)`, c.ID, c.AdminID)
	e.Exec(`INSERT INTO products (id, tenant_id, name, sku, description, price_minor) VALUES ($1, $2, $3, $4, $5, 10000)`,
		c.ProductID, c.ID, c.Mark+" remera", c.Mark+"-REM", c.Mark+" algodón")
	e.Exec(`INSERT INTO products (id, tenant_id, name, price_minor) VALUES ($1, $2, $3, 300)`, c.SpareProductID, c.ID, c.Mark+" sticker")
	e.Exec(`INSERT INTO orders (id, tenant_id, conversation_id, contact_id, number, status, currency, total_minor, created_by)
		VALUES ($1, $2, $3, $4, 1, 'draft', 'ARS', 20000, $5)`, c.DraftOrderID, c.ID, c.ConversationID, c.ContactID, c.AdminID)
	e.Exec(`INSERT INTO orders (id, tenant_id, conversation_id, contact_id, number, status, currency, total_minor, payment_method, payment_url, sent_at, created_by)
		VALUES ($1, $2, $3, $4, 2, 'sent', 'ARS', 10000, 'link', $5, now(), $6)`,
		c.SentOrderID, c.ID, c.ConversationID, c.ContactID, "https://pago.example.com/"+c.Mark, c.AdminID)
	for _, o := range []struct {
		order uuid.UUID
		qty   int
	}{{c.DraftOrderID, 2}, {c.SentOrderID, 1}} {
		e.Exec(`INSERT INTO order_lines (tenant_id, order_id, position, kind, product_id, name, sku, unit_minor, quantity, amount_minor)
			VALUES ($1, $2, 0, 'product', $3, $4, $5, 10000, $6, $7)`, c.ID, o.order, c.ProductID, c.Mark+" remera", c.Mark+"-REM", o.qty, 10000*o.qty)
	}
}
