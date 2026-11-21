package usecase

import (
	"fmt"

	"github.com/gofrs/uuid"
)

type EntityExistsError struct {
	Msg string
}

func (e *EntityExistsError) Error() string {
	return e.Msg
}

func NewEntityExistsError(msg string) *EntityExistsError {
	return &EntityExistsError{
		Msg: msg,
	}
}

type EntityNotFoundError struct {
	Msg string
}

func (e *EntityNotFoundError) Error() string {
	return e.Msg
}

func NewEntityNotFoundError(msg string) *EntityNotFoundError {
	return &EntityNotFoundError{
		Msg: msg,
	}
}

type UserNotFoundError struct {
	Msg string
}

func (e *UserNotFoundError) Error() string {
	return e.Msg
}

func NewUserNotFoundError(userId uuid.UUID) *UserNotFoundError {
	return &UserNotFoundError{
		Msg: fmt.Sprintf("user with id %v not found", userId),
	}
}

type ProjectNotFoundError struct {
	Msg string
}

func (e *ProjectNotFoundError) Error() string {
	return e.Msg
}

func NewProjectNotFoundError(projectId uuid.UUID) *ProjectNotFoundError {
	return &ProjectNotFoundError{
		Msg: fmt.Sprintf("project with id %v not found", projectId),
	}
}

type EntityIncompleteError struct {
	Msg string
}

func (e *EntityIncompleteError) Error() string {
	return e.Msg
}

func NewEntityIncompleteError(msg string) *EntityIncompleteError {
	return &EntityIncompleteError{
		Msg: msg,
	}
}

type ProjectHasTimeEntriesError struct {
	Msg string
}

func (e *ProjectHasTimeEntriesError) Error() string {
	return e.Msg
}

func NewProjectHasTimeEntriesError(projectId uuid.UUID) *ProjectHasTimeEntriesError {
	return &ProjectHasTimeEntriesError{
		Msg: fmt.Sprintf("project with id %v has time entries and cannot be deleted", projectId),
	}
}

// AccountDeletionUnavailableError means the server cannot delete the Keycloak
// identity because no admin client is configured.
type AccountDeletionUnavailableError struct {
	Msg string
}

func (e *AccountDeletionUnavailableError) Error() string {
	return e.Msg
}

func NewAccountDeletionUnavailableError() *AccountDeletionUnavailableError {
	return &AccountDeletionUnavailableError{
		Msg: "account deletion is not configured on this server",
	}
}

// AccountDeletionIdentityError means the application data was removed but the
// Keycloak user could not be deleted. The operation can be retried.
type AccountDeletionIdentityError struct {
	Err error
}

func (e *AccountDeletionIdentityError) Error() string {
	return fmt.Sprintf("failed to delete the Keycloak user: %v", e.Err)
}

func (e *AccountDeletionIdentityError) Unwrap() error {
	return e.Err
}

func NewAccountDeletionIdentityError(err error) *AccountDeletionIdentityError {
	return &AccountDeletionIdentityError{Err: err}
}
