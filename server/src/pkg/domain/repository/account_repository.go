package repository

import (
	"timeasy-server/pkg/domain/model"

	"github.com/gofrs/uuid"
)

// AccountRepository removes all application data that belongs to a user.
type AccountRepository interface {
	// GetDeletionSummary returns the amount of data the user owns. It is used
	// for the confirmation dialog; it is not authoritative.
	GetDeletionSummary(userID uuid.UUID) (*model.AccountDeletionSummary, error)

	// DeleteUserData hard-deletes the user's private projects and time entries,
	// removes team memberships, transfers shared team projects to a remaining
	// admin and cleans up the changelog. It runs in a single transaction.
	DeleteUserData(userID uuid.UUID) error
}
