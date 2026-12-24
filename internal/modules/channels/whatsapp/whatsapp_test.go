package whatsapp_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

const (
	phoneID  = "200000000000001"
	wabaID   = "300000000000001"
	token    = "EAAGtesttokentesttokentesttoken"
	appSecr  = "0123456789abcdef0123456789abcdef"
	fakeVers = "v24.0"
)

// fakeMeta is a Graph API double. handle answers by path; calls are recorded.
type fakeMeta struct {
	mu     sync.Mutex
	calls  []string
	bodies []map[string]any
	handle func(w http.ResponseWriter, r *http.Request)
}

func newMeta(t *testing.T, h func(w http.ResponseWriter, r *http.Request)) (*fakeMeta, *whatsapp.Client) {
	t.Helper()
	m := &fakeMeta{handle: h}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer "+token, r.Header.Get("Authorization"))
		m.mu.Lock()
		m.calls = append(m.calls, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/"+fakeVers+"/"))
		if r.Body != nil {
			b, _ := io.ReadAll(r.Body)
			var v map[string]any
			_ = json.Unmarshal(b, &v)
			m.bodies = append(m.bodies, v)
		}
		m.mu.Unlock()
		m.handle(w, r)
	}))
	t.Cleanup(srv.Close)
	return m, whatsapp.NewClient(srv.URL, fakeVers)
}

func graphErr(w http.ResponseWriter, status, code int) {
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `{"error":{"message":"x","type":"OAuthException","code":`+itoa(code)+`}}`)
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func account() integrations.Account {
	return integrations.Account{ExternalID: phoneID,
		Config:      map[string]string{whatsapp.FieldPhoneNumberID: phoneID, whatsapp.FieldBusinessAccountID: wabaID},
		Credentials: map[string]string{whatsapp.FieldAccessToken: token, whatsapp.FieldAppSecret: appSecr}}
}

// ---- provider ----

func TestNormalize(t *testing.T) {
	p := whatsapp.Provider{}
	a, err := p.Normalize(map[string]string{"phone_number_id": " " + phoneID + " ", "business_account_id": wabaID},
		map[string]string{"access_token": token + "\n", "app_secret": appSecr})
	require.NoError(t, err)
	require.Equal(t, phoneID, a.ExternalID)
	require.Equal(t, token, a.Credentials["access_token"])

	_, err = p.Normalize(map[string]string{"phone_number_id": "+54 9 11", "business_account_id": "abc"},
		map[string]string{"access_token": "short", "app_secret": "secret with spaces"})
	var v *integrations.ValidationError
	require.ErrorAs(t, err, &v)
	require.Len(t, v.Fields, 4)
	for _, f := range v.Fields {
		require.NotContains(t, f.Field+f.Code, "short", "no value in the error")
	}
}

func okMeta(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/"+phoneID):
		_, _ = io.WriteString(w, `{"id":"`+phoneID+`","display_phone_number":"+54 11 5555-0000","verified_name":"Tienda Demo","quality_rating":"GREEN"}`)
	case strings.HasSuffix(r.URL.Path, "/phone_numbers"):
		_, _ = io.WriteString(w, `{"data":[{"id":"1"},{"id":"`+phoneID+`"}],"paging":{"cursors":{"after":"x"}}}`)
	case strings.HasSuffix(r.URL.Path, "/message_templates"):
		_, _ = io.WriteString(w, `{"data":[]}`)
	default:
		http.NotFound(w, r)
	}
}

func TestDescribe_ChecksTheThreeThingsAndDescribes(t *testing.T) {
	m, c := newMeta(t, okMeta)
	got, err := whatsapp.Provider{Graph: c}.Describe(context.Background(), account())
	require.NoError(t, err)
	require.Equal(t, map[string]string{"display_phone_number": "+54 11 5555-0000", "verified_name": "Tienda Demo"}, got)
	require.Equal(t, []string{"GET " + phoneID, "GET " + wabaID + "/phone_numbers", "GET " + wabaID + "/message_templates"}, m.calls)
}

func TestDescribe_Rejections(t *testing.T) {
	cases := map[string]struct {
		h    func(w http.ResponseWriter, r *http.Request)
		want error
		code string
	}{
		"token invalid": {func(w http.ResponseWriter, _ *http.Request) { graphErr(w, 401, 190) }, integrations.ErrRejected, ""},
		"meta down":     {func(w http.ResponseWriter, _ *http.Request) { graphErr(w, 500, 2) }, integrations.ErrUnavailable, ""},
		"number not in the account": {func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/phone_numbers") {
				_, _ = io.WriteString(w, `{"data":[{"id":"1"}]}`)
				return
			}
			okMeta(w, r)
		}, integrations.ErrRejected, whatsapp.RejectPhoneNotInAccount},
		"no permission on templates": {func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/message_templates") {
				graphErr(w, 403, 200)
				return
			}
			okMeta(w, r)
		}, integrations.ErrRejected, whatsapp.RejectMissingPermission},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, cl := newMeta(t, c.h)
			_, err := whatsapp.Provider{Graph: cl}.Describe(context.Background(), account())
			require.ErrorIs(t, err, c.want)
			require.NotContains(t, err.Error(), token)
			var rej *integrations.RejectedError
			if c.code != "" {
				require.ErrorAs(t, err, &rej)
				require.Equal(t, c.code, rej.Code)
			} else {
				require.False(t, errors.As(err, &rej))
			}
		})
	}
}

// ---- webhook ----

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	return b
}

func TestReceive_Signature(t *testing.T) {
	body := fixture(t, "messages.json")
	creds := map[string]string{whatsapp.FieldAppSecret: appSecr}
	h := http.Header{}
	h.Set(whatsapp.HeaderSignature, whatsapp.Sign([]byte(appSecr), body))
	evs, err := whatsapp.Adapter{}.Receive(creds, h, body, time.Now())
	require.NoError(t, err)
	require.NotEmpty(t, evs)

	for name, hdr := range map[string]string{
		"missing":      "",
		"wrong secret": whatsapp.Sign([]byte("another-secret-another-secret"), body),
		"no prefix":    strings.TrimPrefix(whatsapp.Sign([]byte(appSecr), body), "sha256="),
		"not hex":      "sha256=zz",
	} {
		t.Run(name, func(t *testing.T) {
			h := http.Header{}
			h.Set(whatsapp.HeaderSignature, hdr)
			_, err := whatsapp.Adapter{}.Receive(creds, h, body, time.Now())
			require.ErrorIs(t, err, channels.ErrUnauthorized)
		})
	}
	t.Run("tampered body", func(t *testing.T) {
		_, err := whatsapp.Adapter{}.Receive(creds, h, append([]byte(" "), body...), time.Now())
		require.ErrorIs(t, err, channels.ErrUnauthorized)
	})
	t.Run("no app secret stored never validates", func(t *testing.T) {
		h := http.Header{}
		h.Set(whatsapp.HeaderSignature, whatsapp.Sign(nil, body))
		_, err := whatsapp.Adapter{}.Receive(map[string]string{}, h, body, time.Now())
		require.ErrorIs(t, err, channels.ErrUnauthorized)
	})
}

func TestParse_WholeBatch(t *testing.T) {
	evs, err := whatsapp.Parse(fixture(t, "messages.json"))
	require.NoError(t, err)
	byID := map[string]channels.InboundEvent{}
	for _, e := range evs {
		require.NoError(t, e.Validate())
		require.Equal(t, phoneID, e.AccountRef)
		byID[e.EventID] = e
	}
	// 13 messages + 3 statuses - 1 unknown status.
	require.Len(t, evs, 15)

	text := byID["wamid.T1"]
	require.Equal(t, channels.KindMessage, text.Kind)
	require.Equal(t, "AR.Ab12Cd34Ef56", text.ContactRef, "the BSUID wins over the phone")
	require.Equal(t, "Ana", text.ContactName)
	require.Equal(t, "hola", text.Text)
	require.Equal(t, time.Unix(1765700000, 0).UTC(), text.OccurredAt, "Meta's time, not the arrival")
	require.Equal(t, "+5491100000001", text.ContactPhone, "the wa_id as the contact's phone, as received")

	img := byID["wamid.I1"]
	require.Equal(t, "5491100000002", img.ContactRef, "no BSUID: the wa_id exactly as received")
	require.Equal(t, channels.ContentImage, img.ContentType)
	require.Equal(t, "la factura", img.Text)
	require.Equal(t, "Beto", img.ContactName)

	require.Equal(t, []channels.InboundMedia{{Ref: "m1", MimeType: "image/jpeg", Class: "image"}}, img.Media)

	doc := byID["wamid.D1"]
	require.Empty(t, doc.Text, "a document's text is its caption only")
	require.Len(t, doc.Media, 1)
	require.Equal(t, "m2", doc.Media[0].Ref)
	require.Equal(t, "presupuesto.pdf", doc.Media[0].Filename)
	loc := byID["wamid.L1"]
	require.Equal(t, "-34.603700,-58.381600", loc.Text)
	require.NotNil(t, loc.Location)
	require.InDelta(t, -34.6037, loc.Location.Latitude, 1e-9)
	require.InDelta(t, -58.3816, loc.Location.Longitude, 1e-9)
	require.Equal(t, "Carla, Dani", byID["wamid.C1"].Text)
	require.Equal(t, channels.ContentText, byID["wamid.B1"].ContentType)
	require.Equal(t, "Sí, confirmo", byID["wamid.B1"].Text)
	unsupported := byID["wamid.U1:unsupported"]
	require.Equal(t, channels.ContentUnsupported, unsupported.ContentType)
	require.Equal(t, "wamid.U1", unsupported.MessageID, "an own event id, so the real content resent under the same wamid is not a repeat")
	require.Equal(t, channels.ContentAudio, byID["wamid.A1"].ContentType)
	require.Empty(t, byID["wamid.A1"].Text)
	require.Equal(t, []channels.InboundMedia{{Ref: "m4", MimeType: "audio/ogg", Class: "voice"}}, byID["wamid.V1"].Media,
		"a voice note keeps its class and the mime type without parameters")
	place := byID["wamid.P1"].Location
	require.NotNil(t, place)
	require.Equal(t, "Obelisco", place.Name)
	require.Equal(t, "Av. 9 de Julio", place.Address)
	require.Nil(t, byID["wamid.Q1"].Location, "coordinates out of range keep only the text")
	re := byID["wamid.R1"]
	require.Equal(t, channels.KindReaction, re.Kind, "spec 0045: a reaction is its own kind")
	require.Equal(t, "wamid.X", re.MessageID, "the message it points at")
	require.Equal(t, "x", re.Text, "conversations checks that it is one emoji")
	gone := byID["wamid.R2"]
	require.Equal(t, channels.KindReaction, gone.Kind)
	require.Empty(t, gone.Text, "no emoji: the contact removed its reaction")

	del := byID["wamid.O1:delivered"]
	require.Equal(t, channels.KindStatus, del.Kind)
	require.Equal(t, "wamid.O1", del.MessageID)
	require.Equal(t, "AR.Ab12Cd34Ef56", del.ContactRef)
	require.Equal(t, "utility", del.PricingCategory)
	require.NotNil(t, del.Billable)
	require.True(t, *del.Billable)

	failed := byID["wamid.O2:failed"]
	require.Equal(t, channels.StatusFailed, failed.Status)
	require.Equal(t, "131026", failed.FailureCode)
}

func TestParse_Malformed(t *testing.T) {
	for _, b := range []string{``, `{`, `[]`, `{"object":"page","entry":[]}`} {
		_, err := whatsapp.Parse([]byte(b))
		require.ErrorIs(t, err, channels.ErrMalformed, b)
	}
	evs, err := whatsapp.Parse([]byte(`{"object":"whatsapp_business_account","entry":[]}`))
	require.NoError(t, err)
	require.Empty(t, evs)
}

func TestHandshake(t *testing.T) {
	q := func(mode, tok, ch string) map[string][]string {
		return map[string][]string{"hub.mode": {mode}, "hub.verify_token": {tok}, "hub.challenge": {ch}}
	}
	ch, ok := whatsapp.Handshake("url-token", q("subscribe", "url-token", "1158201444"))
	require.True(t, ok)
	require.Equal(t, "1158201444", ch)
	for name, in := range map[string]map[string][]string{
		"wrong token":      q("subscribe", "other", "1"),
		"wrong mode":       q("unsubscribe", "url-token", "1"),
		"no challenge":     q("subscribe", "url-token", ""),
		"markup challenge": q("subscribe", "url-token", "<script>"),
		"repeated":         {"hub.mode": {"subscribe"}, "hub.verify_token": {"x", "url-token"}, "hub.challenge": {"1"}},
	} {
		_, ok := whatsapp.Handshake("url-token", in)
		require.False(t, ok, name)
	}
}

// ---- sending ----

func TestSendText_RecipientField(t *testing.T) {
	m, c := newMeta(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"messaging_product":"whatsapp","messages":[{"id":"wamid.NEW"}]}`)
	})
	s := whatsapp.Sender{Graph: c, PhoneNumberID: phoneID, AccessToken: token}
	id, err := s.SendText(context.Background(), "5491100000001", "hola")
	require.NoError(t, err)
	require.Equal(t, "wamid.NEW", id)
	_, err = s.SendText(context.Background(), "AR.Ab12Cd34Ef56", "hola")
	require.NoError(t, err)

	require.Equal(t, "POST "+phoneID+"/messages", m.calls[0])
	require.Equal(t, "5491100000001", m.bodies[0]["to"])
	require.NotContains(t, m.bodies[0], "recipient")
	require.Equal(t, "AR.Ab12Cd34Ef56", m.bodies[1]["recipient"])
	require.NotContains(t, m.bodies[1], "to", "a BSUID in to is dropped silently by Meta")

	_, err = s.SendText(context.Background(), "549", strings.Repeat("a", whatsapp.MaxTextLen+1))
	require.ErrorIs(t, err, whatsapp.ErrBadText)
	require.Len(t, m.calls, 2, "nothing sent")
}

func TestSend_FailureClasses(t *testing.T) {
	cases := map[string]struct {
		status, code int
		want         whatsapp.Class
	}{
		"token":          {401, 190, whatsapp.ClassToken},
		"rate limit":     {400, 130429, whatsapp.ClassRetry},
		"pair limit":     {400, 131056, whatsapp.ClassRetry},
		"server":         {503, 0, whatsapp.ClassRetry},
		"window closed":  {400, 131047, whatsapp.ClassPermanent},
		"template gone":  {400, 132001, whatsapp.ClassPermanent},
		"generic 4xx":    {400, 100, whatsapp.ClassPermanent},
		"too many calls": {429, 4, whatsapp.ClassRetry},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, cl := newMeta(t, func(w http.ResponseWriter, _ *http.Request) { graphErr(w, c.status, c.code) })
			_, err := whatsapp.Sender{Graph: cl, PhoneNumberID: phoneID, AccessToken: token}.SendText(context.Background(), "549110", "x")
			ge, ok := whatsapp.AsError(err)
			require.True(t, ok)
			require.Equal(t, c.want, ge.Class)
			require.NotContains(t, err.Error(), token)
		})
	}
}

func TestSend_TimeoutAfterTheRequestIsUnknown(t *testing.T) {
	release := make(chan struct{})
	_, cl := newMeta(t, func(_ http.ResponseWriter, _ *http.Request) { <-release })
	defer close(release)
	cl.HTTP.Timeout = 200 * time.Millisecond
	_, err := whatsapp.Sender{Graph: cl, PhoneNumberID: phoneID, AccessToken: token}.SendText(context.Background(), "549110", "x")
	ge, ok := whatsapp.AsError(err)
	require.True(t, ok)
	require.Equal(t, whatsapp.ClassUnknown, ge.Class, "Meta may have taken it: never retried on its own")
}

func TestSend_NoConnectionIsRetry(t *testing.T) {
	cl := whatsapp.NewClient("http://127.0.0.1:1", fakeVers)
	_, err := whatsapp.Sender{Graph: cl, PhoneNumberID: phoneID, AccessToken: token}.SendText(context.Background(), "549110", "x")
	ge, ok := whatsapp.AsError(err)
	require.True(t, ok)
	require.Equal(t, whatsapp.ClassRetry, ge.Class)
}

func TestSendTemplate_Parameters(t *testing.T) {
	m, c := newMeta(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"messages":[{"id":"wamid.T"}]}`)
	})
	s := whatsapp.Sender{Graph: c, PhoneNumberID: phoneID, AccessToken: token}
	_, err := s.SendTemplate(context.Background(), "549110", whatsapp.TemplateSend{Name: "order_ready", Language: "es_AR",
		Variables: map[string]string{"10": "z", "2": "b", "1": "a"}})
	require.NoError(t, err)
	tpl := m.bodies[0]["template"].(map[string]any)
	params := tpl["components"].([]any)[0].(map[string]any)["parameters"].([]any)
	require.Equal(t, []string{"a", "b", "z"}, []string{
		params[0].(map[string]any)["text"].(string), params[1].(map[string]any)["text"].(string), params[2].(map[string]any)["text"].(string)})

	_, err = s.SendTemplate(context.Background(), "549110", whatsapp.TemplateSend{Name: "welcome", Language: "es", Named: true,
		Variables: map[string]string{"first_name": "Ana"}})
	require.NoError(t, err)
	p := m.bodies[1]["template"].(map[string]any)["components"].([]any)[0].(map[string]any)["parameters"].([]any)[0].(map[string]any)
	require.Equal(t, "first_name", p["parameter_name"])

	_, err = s.SendTemplate(context.Background(), "549110", whatsapp.TemplateSend{Name: "Bad Name", Language: "es"})
	require.ErrorIs(t, err, whatsapp.ErrBadTemplate)
}

func TestTemplates_ApprovedBodyOnly(t *testing.T) {
	body := fixture(t, "templates.json")
	m, c := newMeta(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "APPROVED", r.URL.Query().Get("status"))
		_, _ = w.Write(body)
	})
	page, err := c.Templates(context.Background(), wabaID, token, "")
	require.NoError(t, err)
	require.Equal(t, "QVFIUnext", page.Next)
	require.Len(t, page.Templates, 2)
	require.Equal(t, "GET "+wabaID+"/message_templates", m.calls[0])

	order := page.Templates[0]
	require.Equal(t, []string{"1", "2"}, order.Variables)
	require.Equal(t, "utility", order.Category)
	out, ok := order.Render(map[string]string{"1": "Ana", "2": "#42"})
	require.True(t, ok)
	require.Equal(t, "Hola Ana, tu pedido #42 está listo. Gracias Ana.", out)
	_, ok = order.Render(map[string]string{"1": "Ana"})
	require.False(t, ok, "missing variable")
	_, ok = order.Render(map[string]string{"1": "Ana", "2": "x", "3": "y"})
	require.False(t, ok, "extra variable")
	_, ok = order.Render(map[string]string{"1": "Ana", "2": " "})
	require.False(t, ok, "blank value")

	welcome := page.Templates[1]
	require.True(t, welcome.Named)
	require.Equal(t, []string{"first_name"}, welcome.Variables)

	_, err = c.Templates(context.Background(), wabaID, token, "../../x")
	require.ErrorIs(t, err, whatsapp.ErrBadTemplate)
}

func TestTemplateByName_ExactMatchOnly(t *testing.T) {
	body := fixture(t, "templates.json")
	_, c := newMeta(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "order_ready", r.URL.Query().Get("name"))
		require.Equal(t, "es_AR", r.URL.Query().Get("language"))
		_, _ = w.Write(body)
	})
	tpl, err := c.TemplateByName(context.Background(), wabaID, token, "order_ready", "es_AR")
	require.NoError(t, err)
	require.Equal(t, []string{"1", "2"}, tpl.Variables)

	// Meta's filter also matches parts of names: "order" is not "order_ready".
	_, c = newMeta(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) })
	_, err = c.TemplateByName(context.Background(), wabaID, token, "order_ready", "es")
	require.ErrorIs(t, err, integrations.ErrTemplateNotFound, "same name, another language")
	_, err = c.TemplateByName(context.Background(), wabaID, token, "with_header_var", "es")
	require.ErrorIs(t, err, integrations.ErrTemplateNotFound, "a variable outside the body cannot be filled")
	_, err = c.TemplateByName(context.Background(), wabaID, token, "pending_one", "es")
	require.ErrorIs(t, err, integrations.ErrTemplateNotFound, "not approved")
}

func TestProviderTemplates_Errors(t *testing.T) {
	a := integrations.Account{ExternalID: phoneID,
		Config:      map[string]string{whatsapp.FieldBusinessAccountID: wabaID},
		Credentials: map[string]string{whatsapp.FieldAccessToken: token}}
	status, code := http.StatusUnauthorized, 190
	_, c := newMeta(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"error":{"code":%d,"message":"x"}}`, code)
	})
	p := whatsapp.Provider{Graph: c}
	_, err := p.Templates(context.Background(), a, "")
	require.ErrorIs(t, err, integrations.ErrRejected, "an expired token")

	status, code = http.StatusForbidden, 200
	_, err = p.Templates(context.Background(), a, "")
	require.ErrorIs(t, err, integrations.ErrUnavailable, "a missing permission must not block sending")
	_, err = p.Template(context.Background(), a, "order_ready", "es")
	require.ErrorIs(t, err, integrations.ErrUnavailable)

	var ve *integrations.ValidationError
	_, err = p.Templates(context.Background(), a, "../x")
	require.ErrorAs(t, err, &ve)
	_, err = p.Template(context.Background(), a, "Bad Name", "es")
	require.ErrorIs(t, err, integrations.ErrTemplateNotFound)
}
