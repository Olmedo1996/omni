//go:build integration

package isolation_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/isolation"
)

// Acceptance criterion 5: every User or Public operation that receives a company runs its
// own attack (spec 0005 §5.2).
func TestCompanyReferences(t *testing.T) {
	w := newWorld(t)
	attacked := 0
	for _, m := range isolation.Modules() {
		for _, op := range m.Operations {
			if op.CompanyRef != isolation.HasCompanyRef {
				continue
			}
			attacked++
			t.Run(op.ID, func(t *testing.T) {
				defer w.On(t)()
				op.Attack(t, w)
			})
		}
	}
	require.NotZero(t, attacked)
}
