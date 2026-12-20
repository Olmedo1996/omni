package app

import (
	"context"

	"github.com/google/uuid"
)

// MoveVisitors gives the visitor sessions of a contact to another one, in the transaction of
// ctx (spec 0037). ids nil moves all of them; otherwise those of ids still on from.
func (s *Service) MoveVisitors(ctx context.Context, from, to uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	moved, err := s.d.Repo.MoveVisitors(ctx, from, to, ids)
	if moved == nil {
		moved = []uuid.UUID{}
	}
	return moved, err
}
