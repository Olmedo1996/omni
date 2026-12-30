package payments

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // Bancard's vPOS signs with MD5; omni only follows it
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
)

// Bancard's vPOS 2.0 (spec 0068): the private key signs every request with an MD5 token, the
// customer pays in Bancard's form inside a page of omni, and Bancard confirms the payment to
// the address the company sets in Bancard's portal. For Bancard, the account's Secret is the
// private key and WebhookSecret the public key.

// bancardDescription is how long a description Bancard shows (version 1.22).
const bancardDescription = 20

// processID is what omni accepts as Bancard's id of a payment in the page's address.
var processID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ValidBancardProcess reports whether id can be Bancard's process id.
func ValidBancardProcess(id string) bool { return processID.MatchString(id) }

func bancardToken(parts ...string) string {
	h := md5.Sum([]byte(strings.Join(parts, ""))) //nolint:gosec // Bancard's scheme
	return hex.EncodeToString(h[:])
}

func (g *Gateway) bancardBase(test bool) string {
	if test {
		return g.BancardTestBase
	}
	return g.BancardBase
}

type bancardAnswer struct {
	Status    string `json:"status"`
	ProcessID string `json:"process_id"`
	Messages  []struct {
		Key   string `json:"key"`
		Level string `json:"level"`
		Dsc   string `json:"dsc"`
	} `json:"messages"`
}

func (a bancardAnswer) has(key string) bool {
	for _, m := range a.Messages {
		if strings.EqualFold(m.Key, key) {
			return true
		}
	}
	return false
}

// bancardPost sends an operation and reads Bancard's answer, also on an error status: Bancard
// says in it what failed. A 5xx or a failed call is ErrProviderUnavailable.
func (g *Gateway) bancardPost(ctx context.Context, test bool, path, public string, op any) (bancardAnswer, int, error) {
	b, err := json.Marshal(map[string]any{"public_key": public, "operation": op})
	if err != nil {
		return bancardAnswer{}, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.bancardBase(test)+path, bytes.NewReader(b))
	if err != nil {
		return bancardAnswer{}, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := g.HTTP.Do(req)
	if err != nil {
		return bancardAnswer{}, 0, fmt.Errorf("%w: %s", domain.ErrProviderUnavailable, req.URL.Host)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil || res.StatusCode >= 500 {
		return bancardAnswer{}, res.StatusCode, fmt.Errorf("%w: status %d", domain.ErrProviderUnavailable, res.StatusCode)
	}
	var out bancardAnswer
	if err := json.Unmarshal(body, &out); err != nil {
		return bancardAnswer{}, res.StatusCode, fmt.Errorf("%w: unreadable answer", domain.ErrProviderUnavailable)
	}
	return out, res.StatusCode, nil
}

// bancardCheck asks for the confirmation of a payment that does not exist: with good keys
// Bancard answers that it found none; with bad ones, that the key or token is wrong.
func (g *Gateway) bancardCheck(ctx context.Context, a app.Account) error {
	const probe = "0"
	ans, code, err := g.bancardPost(ctx, a.Test, "/vpos/api/0.3/single_buy/confirmations", a.WebhookSecret,
		map[string]any{"token": bancardToken(a.Secret, probe, "get_confirmation"), "shop_process_id": 0})
	switch {
	case err != nil:
		return err
	case ans.Status == "success", ans.has("PaymentNotFoundError"):
		return nil
	}
	return fmt.Errorf("%w: status %d", domain.ErrProviderRejected, code)
}

func (g *Gateway) bancardCreate(ctx context.Context, a app.Account, c domain.Checkout) (domain.Link, error) {
	if !strings.EqualFold(c.Currency, "PYG") {
		return domain.Link{}, domain.ErrProviderCurrency
	}
	if c.Process <= 0 || g.PublicBase == "" {
		return domain.Link{}, domain.ErrProviderUnavailable
	}
	spid := strconv.FormatInt(c.Process, 10)
	amount := strconv.FormatInt(c.TotalMinor, 10) + ".00"
	desc := []rune(c.Title)
	if len(desc) > bancardDescription {
		desc = desc[:bancardDescription]
	}
	ans, code, err := g.bancardPost(ctx, a.Test, "/vpos/api/0.3/single_buy", a.WebhookSecret, map[string]any{
		"token": bancardToken(a.Secret, spid, amount, "PYG"), "shop_process_id": c.Process, "amount": amount,
		"currency": "PYG", "description": string(desc), "return_url": c.ReturnURL, "cancel_url": c.ReturnURL,
	})
	if err != nil {
		return domain.Link{}, err
	}
	if ans.Status != "success" || !ValidBancardProcess(ans.ProcessID) {
		return domain.Link{}, fmt.Errorf("%w: status %d", domain.ErrProviderRejected, code)
	}
	u := g.PublicBase + BancardPagePath + ans.ProcessID
	if a.Test {
		u += "?test=1"
	}
	return domain.Link{ID: spid, URL: u}, nil
}

// bancardNotice verifies a confirmation of Bancard: its token is
// md5(private key + shop_process_id + "confirm" + amount + currency). Bancard wants
// {"status":"success"} back.
func (g *Gateway) bancardNotice(a app.Account, r app.NoticeRequest) (domain.Notice, bool, domain.Ack, error) {
	ack := domain.Ack(`{"status":"success"}`)
	var body struct {
		Operation struct {
			Token         string          `json:"token"`
			ShopProcessID json.RawMessage `json:"shop_process_id"`
			Response      string          `json:"response"`
			ResponseCode  string          `json:"response_code"`
			Amount        string          `json:"amount"`
			Currency      string          `json:"currency"`
		} `json:"operation"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		return domain.Notice{}, false, nil, app.ErrBadSignature
	}
	op := body.Operation
	spid := strings.Trim(string(op.ShopProcessID), `"`)
	if _, err := strconv.ParseInt(spid, 10, 64); err != nil || op.Token == "" {
		return domain.Notice{}, false, nil, app.ErrBadSignature
	}
	want := bancardToken(a.Secret, spid, "confirm", op.Amount, op.Currency)
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(op.Token)), []byte(want)) != 1 {
		return domain.Notice{}, false, nil, app.ErrBadSignature
	}
	amount, ok := domain.MinorUnits(op.Amount, op.Currency)
	if !ok {
		amount = -1 // never matches
	}
	return domain.Notice{PaymentID: spid, LinkID: spid, Paid: op.Response == "S" && op.ResponseCode == "00",
		Currency: op.Currency, AmountMinor: amount}, true, ack, nil
}
