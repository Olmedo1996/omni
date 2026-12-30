//go:build integration

package isolation_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/isolation"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// declared returns the declaration of every operation by id.
func declared() map[string]isolation.Operation {
	out := map[string]isolation.Operation{}
	for _, m := range isolation.Modules() {
		for _, op := range m.Operations {
			out[op.ID] = op
		}
	}
	return out
}

// request is one request built from the contract and the registry.
type request struct {
	method, path string
	query        url.Values
	body         map[string]any
	headers      map[string]string
	// file, when set, makes the body multipart/form-data: the file in the part named file
	// and each body property as a plain field.
	file *upload
	// raw, when set, is the body as application/octet-stream.
	raw []byte
}

type upload struct {
	name string
	data []byte
}

// newRequest builds a valid request of company c: its ids in the parameters and the
// example body.
func newRequest(co isolation.ContractOperation, op isolation.Operation, c isolation.Company) request {
	r := request{method: co.Method, path: co.Path, query: url.Values{}}
	if op.Body != nil {
		// A deep copy: setting an id must not change the maps of the registry.
		raw, err := json.Marshal(op.Body(c))
		if err == nil {
			err = json.Unmarshal(raw, &r.body)
		}
		if err != nil {
			panic("isolation: example body: " + err.Error())
		}
	}
	if op.Upload != nil {
		name, data := op.Upload(c)
		r.file = &upload{name: name, data: data}
	}
	if op.Raw != nil {
		r.raw = op.Raw(c)
	}
	if op.Headers != nil {
		r.headers = op.Headers(c)
	}
	for name, ref := range op.PathIDs {
		r.setParam(name, ref(c))
	}
	for name, ref := range op.BodyIDs {
		r.setProperty(name, ref(c))
	}
	for name, value := range op.Plain {
		if placeholder := "{" + name + "}"; strings.Contains(r.path, placeholder) {
			r.path = strings.Replace(r.path, placeholder, value, 1)
		} else {
			r.query.Set(name, value)
		}
	}
	return r
}

// withID returns op with one of its references pointing to v.
func withID(op isolation.Operation, name string, inBody bool, v uuid.UUID) isolation.Operation {
	op.PathIDs, op.BodyIDs = maps.Clone(op.PathIDs), maps.Clone(op.BodyIDs)
	refs := op.PathIDs
	if inBody {
		refs = op.BodyIDs
	}
	refs[name] = func(isolation.Company) uuid.UUID { return v }
	if body, ok := op.BodyFor[name]; ok && inBody {
		op.Body = body
	}
	return op
}

// setParam puts an id in a path parameter, or in the query if the path does not have it.
func (r *request) setParam(name string, v uuid.UUID) {
	if placeholder := "{" + name + "}"; strings.Contains(r.path, placeholder) {
		r.path = strings.Replace(r.path, placeholder, v.String(), 1)
		return
	}
	r.query.Set(name, v.String())
}

// setProperty puts an id in a body property: "a", "a.b", "a[]" or "a[].b".
func (r *request) setProperty(path string, v uuid.UUID) {
	if r.body == nil {
		r.body = map[string]any{}
	}
	setIn(r.body, strings.Split(path, "."), v)
}

func setIn(at map[string]any, path []string, v uuid.UUID) {
	name, isArray := strings.CutSuffix(path[0], "[]")
	switch {
	case len(path) == 1 && isArray:
		at[name] = []any{v}
	case len(path) == 1:
		at[name] = v
	case isArray:
		items, _ := at[name].([]any)
		if len(items) == 0 {
			items = []any{map[string]any{}}
			at[name] = items
		}
		setIn(items[0].(map[string]any), path[1:], v)
	default:
		next, ok := at[name].(map[string]any)
		if !ok {
			next = map[string]any{}
			at[name] = next
		}
		setIn(next, path[1:], v)
	}
}

func TestSetProperty(t *testing.T) {
	v := id.New()
	r := request{body: map[string]any{"list": []any{map[string]any{"keep": 1}}}}
	for _, path := range []string{"a", "b.c", "d[]", "list[].id"} {
		r.setProperty(path, v)
	}
	require.Equal(t, map[string]any{
		"a": v, "b": map[string]any{"c": v}, "d": []any{v},
		"list": []any{map[string]any{"keep": 1, "id": v}},
	}, r.body)
}

func (r request) send(t *testing.T, c *testkit.Client) *httptest.ResponseRecorder {
	t.Helper()
	path := r.path
	if len(r.query) > 0 {
		path += "?" + r.query.Encode()
	}
	c.Extra = r.headers
	defer func() { c.Extra = nil }()
	if r.file != nil {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		for name, value := range r.body {
			require.NoError(t, mw.WriteField(name, fmt.Sprint(value)))
		}
		fw, err := mw.CreateFormFile("file", r.file.name)
		require.NoError(t, err)
		_, err = fw.Write(r.file.data)
		require.NoError(t, err)
		require.NoError(t, mw.Close())
		return c.DoRaw(r.method, path, &b, mw.FormDataContentType())
	}
	if r.raw != nil {
		return c.DoRaw(r.method, path, bytes.NewReader(r.raw), "application/octet-stream")
	}
	body := ""
	if r.body != nil {
		raw, err := json.Marshal(r.body)
		require.NoError(t, err)
		body = string(raw)
	}
	return c.Do(r.method, path, body)
}

// is2xx is a success: a 2xx, or a redirect of an operation that answers with one (the
// mailbox sign-in callback, spec 0044).
func is2xx(status int) bool { return status >= 200 && status < 400 }

// newWorld is a world over a new database.
func newWorld(t *testing.T) *isolation.World {
	t.Helper()
	return isolation.NewWorld(testkit.New(t, isolation.Configure))
}

// The leak detector must fire on a legitimate response of B: otherwise "no leak" would
// mean nothing.
func TestLeakDetector(t *testing.T) {
	w := newWorld(t)
	admin := w.Admin(w.B)
	rec := admin.Do(http.MethodGet, "/api/v1/tenant/members", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	leaks := isolation.Leaks(rec, w.B)
	require.Contains(t, leaks, "a text marked "+w.B.Mark)
	require.Contains(t, leaks, "id "+w.B.AgentID.String())
	require.Empty(t, isolation.Leaks(rec, w.A))
}

// Acceptance criteria 2, 3, 4 and 6: every operation on the active company, attacked from
// an admin of A (spec 0005 §5.2).
func TestTenantOperations(t *testing.T) {
	w := newWorld(t)
	outsider := w.Outsider()
	ops := declared()

	attacked := 0
	for _, co := range realContract(t) {
		op := ops[co.ID]
		if op.Class != isolation.Tenant {
			continue
		}
		attacked++
		t.Run(co.ID, func(t *testing.T) {
			defer w.On(t)()
			attackTenantOperation(t, w, outsider, co, op)
		})
	}
	require.NotZero(t, attacked)
}

func attackTenantOperation(t *testing.T, w *isolation.World, outsider *testkit.Client,
	co isolation.ContractOperation, op isolation.Operation) {
	t.Helper()
	bBefore := w.Snapshot(w.B)
	a := w.NewA()
	admin := w.Admin(a)
	aBefore := w.Snapshot(a)

	// Without session.
	require.Equal(t, "unauthorized", testkit.Code(t, newRequest(co, op, a).send(t, w.Env.Anon()), http.StatusUnauthorized))

	// With a session and no active company.
	require.Equal(t, "no_active_tenant", testkit.Code(t, newRequest(co, op, a).send(t, outsider), http.StatusForbidden))

	// A tab that believes B is active.
	admin.Expect = w.B.ID
	stale := newRequest(co, op, a).send(t, admin)
	require.Equal(t, "active_tenant_changed", testkit.Code(t, stale, http.StatusConflict))
	require.Empty(t, isolation.Leaks(stale, w.B))
	admin.Expect = uuid.Nil

	// Each id of B, one at a time, answers like an id that does not exist.
	attackID := func(name string, inBody bool, ofB uuid.UUID) {
		require.Contains(t, strings.Join(bBefore, "\n"), ofB.String(), "%s: the object of B must exist", name)
		send := func(v uuid.UUID) *httptest.ResponseRecorder {
			return newRequest(co, withID(op, name, inBody, v), a).send(t, admin)
		}
		foreign, missing := send(ofB), send(id.New())
		want, declared := op.Rejections[name]
		switch {
		case declared && is2xx(want.Status):
			// An idempotent no-op: identical for B's id and a missing one, saying nothing.
			require.Equal(t, want.Status, foreign.Code, "%s of B", name)
			require.Equal(t, want.Status, missing.Code, "%s that does not exist", name)
			require.Equal(t, withoutFields(t, missing, want.Volatile), withoutFields(t, foreign, want.Volatile), "%s", name)
		default:
			if !declared {
				want = isolation.Rejection{Status: http.StatusNotFound, Code: "not_found"}
			}
			require.Equal(t, want.Code, testkit.Code(t, foreign, want.Status), "%s of B", name)
			require.Equal(t, want.Code, testkit.Code(t, missing, want.Status), "%s that does not exist", name)
			require.Equal(t, testkit.ProblemDetail(t, missing), testkit.ProblemDetail(t, foreign), "%s", name)
		}
		require.Empty(t, isolation.Leaks(foreign, w.B), "%s", name)
	}
	for name, ref := range op.PathIDs {
		attackID(name, false, ref(w.B))
	}
	for name, ref := range op.BodyIDs {
		attackID(name, true, ref(w.B))
	}
	require.Equal(t, aBefore, w.Snapshot(a), "no rejected request changes A")

	// Control: the same request with the ids of A works. Without it, a wrong example
	// would be rejected with B's ids too and the attack would prove nothing.
	a = w.NewA()
	control := newRequest(co, op, a).send(t, w.Admin(a))
	require.True(t, is2xx(control.Code), "control: %d %s", control.Code, control.Body)
	require.Empty(t, isolation.Leaks(control, w.B))

	// The company of B smuggled in the body and the URL is ignored or rejected.
	a = w.NewA()
	admin = w.Admin(a)
	aBefore = w.Snapshot(a)
	var plain *httptest.ResponseRecorder
	if co.Method == http.MethodGet {
		plain = newRequest(co, op, a).send(t, admin)
	}
	r := newRequest(co, op, a)
	if r.body == nil {
		r.body = map[string]any{}
	}
	r.body["tenant_id"] = w.B.ID
	r.query.Set("tenant_id", w.B.ID.String())
	smuggled := r.send(t, admin)
	if smuggled.Code != http.StatusBadRequest && smuggled.Code != http.StatusUnprocessableEntity {
		require.Equal(t, control.Code, smuggled.Code, "smuggled tenant_id: %s", smuggled.Body)
	}
	require.Empty(t, isolation.Leaks(smuggled, w.B))
	if plain != nil && is2xx(smuggled.Code) {
		// An empty list would hide that B was used and filtered by the database.
		if json.Valid(plain.Body.Bytes()) {
			require.JSONEq(t, plain.Body.String(), smuggled.Body.String(), "smuggled tenant_id changes what A reads")
		} else {
			// A file: the same bytes.
			require.Equal(t, plain.Body.String(), smuggled.Body.String(), "smuggled tenant_id changes what A reads")
		}
	}
	if is2xx(smuggled.Code) && co.Method != http.MethodGet && op.ReadOnly == "" {
		require.NotEqual(t, aBefore, w.Snapshot(a), "the change happens in A")
	}

	require.Equal(t, bBefore, w.Snapshot(w.B), "B is untouched")
}

// Acceptance criterion 6, reading side: what a person of A reads about themselves shows
// nothing of B.
func TestUserReadsShowNothingOfB(t *testing.T) {
	w := newWorld(t)
	admin := w.Admin(w.A)
	ops := declared()
	read := 0
	for _, co := range realContract(t) {
		if op := ops[co.ID]; op.Class != isolation.User || co.Method != http.MethodGet {
			continue
		}
		read++
		rec := newRequest(co, ops[co.ID], w.A).send(t, admin)
		require.Equal(t, http.StatusOK, rec.Code, "%s: %s", co.ID, rec.Body)
		require.Empty(t, isolation.Leaks(rec, w.B), co.ID)
	}
	require.NotZero(t, read)
}

var pathParameter = regexp.MustCompile(`\{[^}]+\}`)

// An operation of the active company declared as User or Public would escape the attacks:
// none of those may ask for a company (or, if Public, for a session).
func TestUserAndPublicOperationsNeedNoCompany(t *testing.T) {
	w := newWorld(t)
	ops := declared()
	for _, co := range realContract(t) {
		op := ops[co.ID]
		if op.Class == isolation.Tenant {
			continue
		}
		client := w.Env.Anon()
		if op.Class == isolation.User {
			client = w.Outsider()
		}
		r := newRequest(co, op, w.A)
		r.path = pathParameter.ReplaceAllStringFunc(r.path, func(string) string { return id.New().String() })
		rec := r.send(t, client)
		require.Less(t, rec.Code, http.StatusInternalServerError, "%s: %s", co.ID, rec.Body)
		var problem struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &problem) // an empty body has no code
		require.NotEqual(t, "no_active_tenant", problem.Code, "%s asks for a company: declare it Tenant", co.ID)
		require.NotEqual(t, "unauthorized", problem.Code, "%s: declared %d but asks for a session", co.ID, op.Class)
	}
}

// withoutFields is the body of an answer without the top level fields that differ on every
// request.
func withoutFields(t *testing.T, rec *httptest.ResponseRecorder, fields []string) string {
	t.Helper()
	if len(fields) == 0 {
		return rec.Body.String()
	}
	var obj map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &obj))
	for _, f := range fields {
		delete(obj, f)
	}
	out, err := json.Marshal(obj)
	require.NoError(t, err)
	return string(out)
}
