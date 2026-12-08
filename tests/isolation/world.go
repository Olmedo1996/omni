package isolation

import (
	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// Company is one company of the test world, with the objects the attacks point to.
type Company struct {
	ID         uuid.UUID
	Name       string
	AdminEmail string
	// AgentID is a member that is not the admin.
	AgentID uuid.UUID
	// InvitationID is a pending invitation.
	InvitationID uuid.UUID
}

// World is the environment of the attacks: A attacks, B is attacked.
type World struct {
	Env  *testkit.Env
	A, B Company
}
