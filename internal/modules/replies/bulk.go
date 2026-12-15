package replies

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/replies/app"
	"github.com/Olmedo1996/omni/internal/modules/replies/domain"
)

// BulkMacros lets the bulk operations of conversations apply macros (spec 0026). Bootstrap
// passes it to conversations.Module.UseMacros.
func (m *Module) BulkMacros() conversations.MacroApplier { return bulkMacros{m.svc} }

type bulkMacros struct{ svc *app.Service }

// Version of a macro the person may see.
func (b bulkMacros) Version(ctx context.Context, macro uuid.UUID) (int32, error) {
	m, err := b.svc.GetMacro(ctx, macro)
	if errors.Is(err, domain.ErrNotFound) {
		return 0, conversations.ErrMacroNotFound
	}
	return m.Version, err
}

// Apply runs the macro on one conversation, in the transaction of ctx, all or nothing and
// once per key, with the same rules as an agent applying it by hand (spec 0024).
func (b bulkMacros) Apply(ctx context.Context, conversation, macro uuid.UUID, version int32, key string) (conversations.MacroOutcome, error) {
	res, err := b.svc.ApplyMacro(ctx, conversation, macro, version, key)
	var na *domain.NotApplicableError
	switch {
	case errors.As(err, &na):
		out := conversations.MacroOutcome{}
		if len(na.Problems) > 0 {
			out.Problem = na.Problems[0].Reason
		}
		return out, conversations.ErrMacroNotApplicable
	case errors.Is(err, domain.ErrMacroChanged):
		return conversations.MacroOutcome{}, conversations.ErrMacroChanged
	case errors.Is(err, domain.ErrNotFound):
		return conversations.MacroOutcome{}, conversations.ErrNotFound
	case err != nil:
		return conversations.MacroOutcome{}, err
	}
	changed := false
	for _, r := range res.Results {
		if r.Outcome == domain.OutcomeApplied {
			changed = true
		}
	}
	return conversations.MacroOutcome{Changed: changed}, nil
}
