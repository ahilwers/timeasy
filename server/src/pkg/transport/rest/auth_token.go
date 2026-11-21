package rest

import (
	"time"

	"github.com/gofrs/uuid"
)

type AuthToken interface {
	GetUserId() (uuid.UUID, error)
	GetRoles() ([]string, error)
	HasRole(role string) (bool, error)
	// GetAuthTime returns when the user originally authenticated. Keycloak
	// keeps this stable across token refreshes, so destructive operations can
	// require a fresh login.
	GetAuthTime() (time.Time, error)
}
