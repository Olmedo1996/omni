//go:build integration

package tenancy_test

import (
	"testing"

	"github.com/Olmedo1996/omni/tests/testkit"
)

const (
	origin   = testkit.Origin
	password = testkit.Password
)

var discard = testkit.Discard

// env is the shared test environment plus the helpers that only tenancy needs.
type env struct{ *testkit.Env }

type client = testkit.Client

func newEnv(t *testing.T, opts ...testkit.Option) *env {
	t.Helper()
	return &env{testkit.New(t, opts...)}
}
