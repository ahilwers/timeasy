package rest

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"

	"timeasy-server/pkg/usecase"
)

const (
	// accountDeletionConfirmation is the literal the client has to send. It
	// makes accidental DELETEs from stale clients unlikely.
	accountDeletionConfirmation = "DELETE"
	// maxAccountDeletionAuthAge requires a fresh Keycloak login for account
	// deletion. Token refreshes keep the original auth_time, so this cannot be
	// satisfied by a routinely refreshed session.
	maxAccountDeletionAuthAge = 5 * time.Minute
)

// AccountHandler implements the account deletion endpoints. They are
// deliberately outside the subscription middleware: a user without an active
// subscription must still be able to delete their account.
type AccountHandler struct {
	usecase usecase.AccountUsecase
}

func NewAccountHandler(usecase usecase.AccountUsecase) *AccountHandler {
	return &AccountHandler{
		usecase: usecase,
	}
}

// GetDeletionInfo returns the data and subscription summary shown before the
// user confirms the deletion.
// GET /api/v1/account/deletion-info
func (h *AccountHandler) GetDeletionInfo(c *gin.Context) {
	userID, ok := h.userIDFromContext(c)
	if !ok {
		return // response already written
	}

	info, err := h.usecase.GetDeletionInfo(c.Request.Context(), userID)
	if err != nil {
		LogHandlerError("GetDeletionInfo", err, "userID: "+userID.String())
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "account_deletion_info_failed",
			"message": "Could not load the account information. Please try again later.",
		})
		return
	}
	c.JSON(http.StatusOK, info)
}

// DeleteAccount deletes the authenticated user's application data and Keycloak
// identity. A fresh login is required, and the client must send
// {"confirmation":"DELETE"}.
// DELETE /api/v1/account
func (h *AccountHandler) DeleteAccount(c *gin.Context) {
	authToken, ok := GetAuthTokenFromContext(c)
	if !ok {
		slog.Error("Auth token not found in context for account deletion",
			"path", c.Request.URL.Path,
			"method", c.Request.Method)
		c.String(http.StatusUnauthorized, "Unauthorized")
		return
	}

	userID, err := authToken.GetUserId()
	if err != nil {
		slog.Error("Failed to get user ID from token for account deletion", "error", err)
		c.String(http.StatusUnauthorized, "Unauthorized")
		return
	}

	if !isFreshAccountDeletionAuth(authToken) {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "reauth_required",
			"message": "Please sign in again before deleting your account.",
		})
		return
	}

	var request struct {
		Confirmation string `json:"confirmation"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || request.Confirmation != accountDeletionConfirmation {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "confirmation_required",
			"message": "Send confirmation DELETE to permanently delete the account.",
		})
		return
	}

	result, err := h.usecase.DeleteAccount(c.Request.Context(), userID)
	if err != nil {
		var unavailable *usecase.AccountDeletionUnavailableError
		if errors.As(err, &unavailable) {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"error":   "account_deletion_unavailable",
				"message": "Account deletion is not configured on this server.",
			})
			return
		}
		var identityError *usecase.AccountDeletionIdentityError
		if errors.As(err, &identityError) {
			slog.Error("Account data deleted but Keycloak user is still present",
				"error", err, "userID", userID)
			c.JSON(http.StatusBadGateway, gin.H{
				"error":   "account_deletion_incomplete",
				"message": "Your data was deleted, but the sign-in account could not be removed. Please contact support.",
			})
			return
		}
		LogHandlerError("DeleteAccount", err, "userID: "+userID.String())
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "account_deletion_failed",
			"message": "Could not delete the account. Please try again later.",
		})
		return
	}

	c.JSON(http.StatusOK, result)
}

func (h *AccountHandler) userIDFromContext(c *gin.Context) (uuid.UUID, bool) {
	authToken, ok := GetAuthTokenFromContext(c)
	if !ok {
		slog.Error("Auth token not found in context for account request",
			"path", c.Request.URL.Path,
			"method", c.Request.Method)
		c.String(http.StatusUnauthorized, "Unauthorized")
		return uuid.Nil, false
	}
	userID, err := authToken.GetUserId()
	if err != nil {
		slog.Error("Failed to get user ID from token", "error", err)
		c.String(http.StatusUnauthorized, "Unauthorized")
		return uuid.Nil, false
	}
	return userID, true
}

func isFreshAccountDeletionAuth(authToken AuthToken) bool {
	authTime, err := authToken.GetAuthTime()
	if err != nil {
		// Without auth_time the server cannot prove a fresh login; fail closed.
		return false
	}
	return time.Since(authTime) <= maxAccountDeletionAuthAge
}
