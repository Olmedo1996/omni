package bootstrap

import (
	"context"
	"errors"
	"fmt"

	"github.com/Olmedo1996/omni/internal/modules/attributes"
	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
)

// attributeValues lets the attributes module count and clean the values stored on contacts and
// conversations (spec 0038), in the transaction of the caller.
type attributeValues struct {
	contacts      *contacts.Module
	conversations *conversations.Module
	inboxes       *inboxes.Module
}

// InboxExists implements attributes.Values (spec 0053).
func (a attributeValues) InboxExists(ctx context.Context, inbox uuid.UUID) (bool, error) {
	if a.inboxes == nil {
		return false, nil
	}
	_, err := a.inboxes.Get(ctx, inbox)
	switch {
	case errors.Is(err, inboxes.ErrNotFound):
		return false, nil
	case err != nil:
		return false, err
	}
	return true, nil
}

var _ attributes.Values = attributeValues{}

type valueStore interface {
	CountAttributeTx(ctx context.Context, key string) (int64, error)
	CountAttributeOptionsTx(ctx context.Context, key string, options []string) (int64, error)
	PurgeAttributeTx(ctx context.Context, key string, limit int) (int64, error)
}

func (a attributeValues) of(model attributes.Model) (valueStore, error) {
	switch model {
	case attributes.ModelContact:
		return a.contacts, nil
	case attributes.ModelConversation:
		return a.conversations, nil
	}
	return nil, fmt.Errorf("bootstrap: attribute model %q", model)
}

func (a attributeValues) Count(ctx context.Context, model attributes.Model, key string) (int64, error) {
	s, err := a.of(model)
	if err != nil {
		return 0, err
	}
	return s.CountAttributeTx(ctx, key)
}

func (a attributeValues) CountOptions(ctx context.Context, model attributes.Model, key string, options []string) (int64, error) {
	s, err := a.of(model)
	if err != nil {
		return 0, err
	}
	return s.CountAttributeOptionsTx(ctx, key, options)
}

func (a attributeValues) Purge(ctx context.Context, model attributes.Model, key string, limit int) (int64, error) {
	s, err := a.of(model)
	if err != nil {
		return 0, err
	}
	return s.PurgeAttributeTx(ctx, key, limit)
}
