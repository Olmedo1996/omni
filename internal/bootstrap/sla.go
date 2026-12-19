package bootstrap

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/automations"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/sla"
)

// wireSLA builds the SLA module (spec 0034) with the business hours of the automations
// module, and connects it to the conversations (the running SLA in their responses) and to
// the rules (the apply_sla action).
func wireSLA(pool *pgxpool.Pool, logger *slog.Logger, aut *automations.Module, conv *conversations.Module) *sla.Module {
	m := sla.New(sla.Deps{Pool: pool, Logger: logger, Hours: aut, Conversations: conv})
	conv.UseSLA(m.Reader())
	aut.UseSLA(m)
	return m
}
