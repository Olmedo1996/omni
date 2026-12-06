// Package identity is the public API of the identity module: users and who the current
// user is. Other packages import only this package, never domain/, app/ or adapters/.
package identity

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/platform/auth"
)

// DevUserEmail is the email of the development user (APP_ENV=development only).
const DevUserEmail = app.DevUserEmail

// DevAuthenticator authenticates every request as the development user.
//
// DEVELOPMENT ONLY: bootstrap registers it only when APP_ENV=development. Spec 0003
// replaces it with the session authenticator.
type DevAuthenticator struct {
	UserID uuid.UUID
}

var _ auth.Authenticator = DevAuthenticator{}

// Authenticate always returns the development user.
func (a DevAuthenticator) Authenticate(*http.Request) (auth.Principal, bool, error) {
	return auth.Principal{UserID: a.UserID}, true, nil
}
