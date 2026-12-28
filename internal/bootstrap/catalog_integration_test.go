//go:build integration

package bootstrap_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type productBody struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	SKU        *string `json:"sku"`
	PriceMinor int64   `json:"price_minor"`
	Active     bool    `json:"active"`
	Version    int     `json:"version"`
}

type orderBody struct {
	ID         string  `json:"id"`
	Number     int64   `json:"number"`
	Status     string  `json:"status"`
	Currency   string  `json:"currency"`
	TotalMinor int64   `json:"total_minor"`
	MessageID  *string `json:"message_id"`
	Version    int     `json:"version"`
	Lines      []struct {
		Kind        string `json:"kind"`
		Name        string `json:"name"`
		UnitMinor   int64  `json:"unit_minor"`
		Quantity    int    `json:"quantity"`
		AmountMinor int64  `json:"amount_minor"`
	} `json:"lines"`
}

// Spec 0067 part 1 through the whole stack with a fake Telegram: the catalog and its currency,
// an order with a copy of its lines, sent once as a message, marked paid by a supervisor or an
// admin only, with its timeline lines, audit and the contact's list.
func TestCatalogOrders_Telegram(t *testing.T) {
	w := newTelegram(t)
	ana := telegramtest.From{ID: 4200000401, FirstName: "Ana"}
	agent := w.e.Login(mustUser(w.e, "agent-orders@example.com", w.tenant, "agent"))
	agent.Activate(w.tenant)

	// Settings: ARS without a row; only an admin changes them.
	st := testkit.Decode[struct {
		Currency string `json:"currency"`
		Version  int    `json:"version"`
	}](t, agent.Do(http.MethodGet, "/api/v1/catalog/settings", ""), http.StatusOK)
	require.Equal(t, "ARS", st.Currency)
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodPut, "/api/v1/catalog/settings", `{"currency":"USD","version":0}`).Code)
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPut, "/api/v1/catalog/settings", `{"currency":"US1","version":0}`).Code)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/catalog/settings", `{"currency":"usd","version":0}`).Code)
	require.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/catalog/settings", `{"currency":"EUR","version":0}`), http.StatusConflict))

	// Products: an admin adds them, a code is unique, an agent may only read.
	shirt := testkit.Decode[productBody](t, w.admin.Do(http.MethodPost, "/api/v1/catalog/products",
		`{"name":"Remera azul","sku":"REM-1","price_minor":1000000}`), http.StatusCreated)
	require.True(t, shirt.Active)
	require.Equal(t, "sku_taken", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/catalog/products",
		`{"name":"Otra","sku":"rem-1","price_minor":1}`), http.StatusConflict))
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodPost, "/api/v1/catalog/products", `{"name":"Gorra","price_minor":1}`).Code)
	hat := testkit.Decode[productBody](t, w.admin.Do(http.MethodPost, "/api/v1/catalog/products",
		`{"name":"Gorra","price_minor":500000,"active":false}`), http.StatusCreated)
	page := testkit.Decode[struct {
		Items []productBody `json:"items"`
	}](t, agent.Do(http.MethodGet, "/api/v1/catalog/products?q=rem", ""), http.StatusOK)
	require.Len(t, page.Items, 1)

	// An order in the conversation: a copy of the lines and the total in the company's currency.
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "quiero dos remeras", nil), ""))
	w.settle()
	conv := w.conversation("4200000401")
	orders := "/api/v1/conversations/" + conv + "/orders"
	require.Equal(t, "empty_order", testkit.Code(t, w.admin.Do(http.MethodPost, orders, `{"lines":[],"payment":{"method":"none"}}`), http.StatusUnprocessableEntity))
	require.Equal(t, "product_inactive", testkit.Code(t, w.admin.Do(http.MethodPost, orders,
		fmt.Sprintf(`{"lines":[{"kind":"product","product_id":%q,"quantity":1}],"payment":{"method":"none"}}`, hat.ID)), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, orders,
		fmt.Sprintf(`{"lines":[{"kind":"product","product_id":%q,"quantity":1}],"payment":{"method":"link","url":"http://pago.example.com"}}`, shirt.ID)).Code)
	o := testkit.Decode[orderBody](t, w.admin.Do(http.MethodPost, orders, fmt.Sprintf(`{"lines":[
		{"kind":"product","product_id":%q,"quantity":2},{"kind":"shipping","label":"Envío","amount_minor":150000}],
		"payment":{"method":"link","url":"https://pago.example.com/l/abc"}}`, shirt.ID)), http.StatusCreated)
	require.Equal(t, int64(1), o.Number)
	require.Equal(t, "draft", o.Status)
	require.Equal(t, "USD", o.Currency)
	require.Equal(t, int64(2150000), o.TotalMinor)
	require.Len(t, o.Lines, 2)

	// A new price leaves the order's copy as it was.
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPatch, "/api/v1/catalog/products/"+shirt.ID,
		fmt.Sprintf(`{"name":"Remera azul","sku":"REM-1","price_minor":1200000,"version":%d}`, shirt.Version)).Code)
	got := testkit.Decode[orderBody](t, w.admin.Do(http.MethodGet, "/api/v1/orders/"+o.ID, ""), http.StatusOK)
	require.Equal(t, int64(1000000), got.Lines[0].UnitMinor)

	// Sent once, as a message of the person; the same version again sends nothing more.
	text := "Pedido #1\n2 x Remera azul: USD 20.000,00\nEnvío: USD 1.500,00\nTotal: USD 21.500,00\nPagar: https://pago.example.com/l/abc"
	send := fmt.Sprintf(`{"text":%q,"version":%d}`, text, o.Version)
	before := len(w.tg.Sent())
	sent := testkit.Decode[orderBody](t, w.admin.Do(http.MethodPost, "/api/v1/orders/"+o.ID+"/send", send), http.StatusOK)
	require.Equal(t, "sent", sent.Status)
	require.NotNil(t, sent.MessageID)
	w.waitDelivery(*sent.MessageID, "sent")
	again := testkit.Decode[orderBody](t, w.admin.Do(http.MethodPost, "/api/v1/orders/"+o.ID+"/send", send), http.StatusOK)
	require.Equal(t, sent.Version, again.Version)
	require.Len(t, w.tg.Sent(), before+1)
	require.Equal(t, text, w.tg.Sent()[len(w.tg.Sent())-1].Text)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND id = $2`, w.tenant, *sent.MessageID))

	// Paid by hand: an agent may not; an admin may, once.
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodPost, "/api/v1/orders/"+o.ID+"/mark-paid", `{}`).Code)
	paid := testkit.Decode[orderBody](t, w.admin.Do(http.MethodPost, "/api/v1/orders/"+o.ID+"/mark-paid", `{"note":"Comprobante 991"}`), http.StatusOK)
	require.Equal(t, "paid", paid.Status)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/orders/"+o.ID+"/mark-paid", `{}`).Code)
	require.Equal(t, "order_closed", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/orders/"+o.ID+"/cancel", ""), http.StatusConflict))
	require.Equal(t, "order_closed", testkit.Code(t, w.admin.Do(http.MethodPatch, "/api/v1/orders/"+o.ID,
		fmt.Sprintf(`{"lines":[{"kind":"shipping","label":"x","amount_minor":1}],"payment":{"method":"none"},"version":%d}`, paid.Version)), http.StatusConflict))
	for kind, n := range map[string]int{"order_sent": 1, "order_paid": 1, "order_cancelled": 0} {
		require.Equal(t, n, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND conversation_id = $2 AND kind = $3`, w.tenant, conv, kind), kind)
	}
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'order_paid' AND fields = '{1}' AND target_id = $2`, w.tenant, o.ID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'order.marked_paid'`, w.tenant))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND changes::text LIKE '%991%'`, w.tenant))

	// A draft cancelled by its creator; the contact lists both.
	draft := testkit.Decode[orderBody](t, w.admin.Do(http.MethodPost, orders, fmt.Sprintf(`{"lines":[{"kind":"product","product_id":%q,"quantity":1}],"payment":{"method":"none"}}`, shirt.ID)), http.StatusCreated)
	require.Equal(t, int64(2), draft.Number)
	require.Equal(t, int64(1200000), draft.TotalMinor)
	require.Equal(t, "cancelled", testkit.Decode[orderBody](t, w.admin.Do(http.MethodPost, "/api/v1/orders/"+draft.ID+"/cancel", ""), http.StatusOK).Status)
	var contact string
	require.NoError(t, w.e.DB.Pool.QueryRow(t.Context(), `SELECT contact_id::text FROM conversations WHERE id = $1`, conv).Scan(&contact))
	list := testkit.Decode[struct {
		Items []orderBody `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/contacts/"+contact+"/orders", ""), http.StatusOK)
	require.Len(t, list.Items, 2)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/catalog/products/"+shirt.ID, "").Code)
	kept := testkit.Decode[orderBody](t, w.admin.Do(http.MethodGet, "/api/v1/orders/"+o.ID, ""), http.StatusOK)
	require.Equal(t, "Remera azul", kept.Lines[0].Name)
}

// Spec 0067 §8: orders made at the same time get their own numbers, and the same order sent
// from two tabs at once goes out once.
func TestCatalogOrders_Concurrent(t *testing.T) {
	w := newTelegram(t)
	ana := telegramtest.From{ID: 4200000402, FirstName: "Ana"}
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "hola", nil), ""))
	w.settle()
	conv := w.conversation("4200000402")
	body := `{"lines":[{"kind":"shipping","label":"Envío","amount_minor":1000}],"payment":{"method":"none"}}`

	const n = 8
	numbers := make(chan int64, n)
	done := make(chan struct{})
	for range n {
		go func() {
			defer func() { done <- struct{}{} }()
			numbers <- testkit.Decode[orderBody](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/orders", body), http.StatusCreated).Number
		}()
	}
	for range n {
		<-done
	}
	close(numbers)
	seen := map[int64]bool{}
	var last string
	for num := range numbers {
		require.False(t, seen[num], "number %d twice", num)
		seen[num] = true
	}
	require.Len(t, seen, n)
	require.NoError(t, w.e.DB.Pool.QueryRow(t.Context(), `SELECT id::text FROM orders WHERE tenant_id = $1 ORDER BY number LIMIT 1`, w.tenant).Scan(&last))

	codes := make(chan int, 2)
	for range 2 {
		go func() {
			codes <- w.admin.Do(http.MethodPost, "/api/v1/orders/"+last+"/send", `{"text":"Pedido #1","version":1}`).Code
		}()
	}
	for range 2 {
		require.Equal(t, http.StatusOK, <-codes)
	}
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND client_message_id = $2`, w.tenant, "order-"+last+"-1"))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'order_sent'`, w.tenant))
}
