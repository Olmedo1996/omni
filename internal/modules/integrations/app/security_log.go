package app

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
)

// event is a security log entry of spec 0008 §10. It holds ids and the provider key
// only: never the account, the configuration, a credential or a token.
func (s *Service) event(ctx context.Context, name, result string, tenant, connection uuid.UUID, provider string) {
	attrs := []slog.Attr{slog.String("event", name), slog.String("result", result), slog.String("provider", provider)}
	if tenant != uuid.Nil {
		attrs = append(attrs, slog.String("tenant_id", tenant.String()))
	}
	if connection != uuid.Nil {
		attrs = append(attrs, slog.String("connection_id", connection.String()))
	}
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "integrations event", attrs...)
}
