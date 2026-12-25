package bootstrap

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/knowledge"
	"github.com/Olmedo1996/omni/internal/modules/webchat"
)

// helpWidgets gives the help center (spec 0049) the key of the web chat its «Escribinos»
// button opens.
type helpWidgets struct{ webchat *webchat.Module }

func (h helpWidgets) WidgetKey(ctx context.Context, inbox uuid.UUID) (string, error) {
	key, err := h.webchat.WidgetKey(ctx, inbox)
	if errors.Is(err, webchat.ErrNotFound) {
		return "", knowledge.ErrNotFound
	}
	return key, err
}
