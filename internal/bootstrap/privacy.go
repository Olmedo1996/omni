package bootstrap

import (
	"github.com/Olmedo1996/omni/internal/modules/ai"
	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/privacy"
)

// useRedactor gives every module that stores what people write the rules that hide sensitive
// data (spec 0066): the receipts of the channels, the messages, the AI's inputs and readings,
// and the contacts' memories. *privacy.Module satisfies each module's Redactor port.
func useRedactor(p *privacy.Module, ch *channels.Module, conv *conversations.Module, aim *ai.Module, con *contacts.Module) {
	ch.UseRedactor(p)
	conv.UseRedactor(p)
	aim.UseRedactor(p)
	con.UseRedactor(p)
}
