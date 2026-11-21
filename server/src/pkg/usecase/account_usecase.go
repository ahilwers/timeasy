package usecase

import (
	"context"
	"log/slog"

	"github.com/gofrs/uuid"

	"timeasy-server/pkg/domain/model"
	"timeasy-server/pkg/domain/repository"
	"timeasy-server/pkg/keycloak"
	"timeasy-server/pkg/subscription"
)

// AccountDeletionInfo is shown before the user confirms the deletion.
type AccountDeletionInfo struct {
	// Enabled is false when the server cannot delete the Keycloak identity
	// (missing admin client configuration). Clients hide the delete action then.
	Enabled       bool                            `json:"enabled"`
	Subscriptions []subscription.SubscriptionInfo `json:"subscriptions"`
	Data          model.AccountDeletionSummary    `json:"data"`
}

// AccountDeletionResult reports what happened to the user's subscriptions.
type AccountDeletionResult struct {
	Deleted      bool                      `json:"deleted"`
	Subscription AccountSubscriptionResult `json:"subscription"`
}

type AccountSubscriptionResult struct {
	// Cancelled is the number of web subscriptions cancelled by the server.
	Cancelled int `json:"cancelled"`
	// StoreSubscriptions lists App Store / Google Play subscriptions that the
	// user still has to cancel in the store.
	StoreSubscriptions []string `json:"storeSubscriptions"`
}

type AccountUsecase interface {
	GetDeletionInfo(ctx context.Context, userID uuid.UUID) (*AccountDeletionInfo, error)
	DeleteAccount(ctx context.Context, userID uuid.UUID) (*AccountDeletionResult, error)
}

type accountUsecase struct {
	repo    repository.AccountRepository
	cleaner subscription.AccountCleaner
	admin   keycloak.AdminClient
}

func NewAccountUsecase(repo repository.AccountRepository, cleaner subscription.AccountCleaner, admin keycloak.AdminClient) AccountUsecase {
	return &accountUsecase{
		repo:    repo,
		cleaner: cleaner,
		admin:   admin,
	}
}

func (u *accountUsecase) GetDeletionInfo(ctx context.Context, userID uuid.UUID) (*AccountDeletionInfo, error) {
	summary, err := u.repo.GetDeletionSummary(userID)
	if err != nil {
		return nil, err
	}

	info := &AccountDeletionInfo{
		Enabled:       u.admin.Enabled(),
		Subscriptions: []subscription.SubscriptionInfo{},
		Data:          *summary,
	}
	if u.cleaner.IsEnabled() {
		subscriptions, subscriptionErr := u.cleaner.ListSubscriptions(ctx, userID.String())
		if subscriptionErr != nil {
			// Billing provider outages must never block the deletion. The user
			// just does not see a subscription warning.
			slog.Warn("Could not load subscriptions for account deletion info",
				"error", subscriptionErr, "userID", userID)
		} else if subscriptions != nil {
			info.Subscriptions = subscriptions
		}
	}
	return info, nil
}

func (u *accountUsecase) DeleteAccount(ctx context.Context, userID uuid.UUID) (*AccountDeletionResult, error) {
	if !u.admin.Enabled() {
		return nil, NewAccountDeletionUnavailableError()
	}

	result := &AccountDeletionResult{
		Deleted: true,
		Subscription: AccountSubscriptionResult{
			StoreSubscriptions: []string{},
		},
	}
	subscriptionStateKnown := true

	if u.cleaner.IsEnabled() {
		subscriptions, subscriptionErr := u.cleaner.ListSubscriptions(ctx, userID.String())
		if subscriptionErr != nil {
			subscriptionStateKnown = false
			slog.Warn("Could not load subscriptions during account deletion",
				"error", subscriptionErr, "userID", userID)
		}

		if len(subscriptions) > 0 {
			cancelled, cancelErr := u.cleaner.CancelWebSubscriptions(ctx, userID.String())
			if cancelErr != nil {
				// The account is still deleted; the user may have to cancel a
				// web subscription manually. Support can follow up.
				slog.Error("Could not cancel all web subscriptions during account deletion",
					"error", cancelErr, "userID", userID)
			}
			result.Subscription.Cancelled = cancelled
		}
		for _, info := range subscriptions {
			if !info.WillBeCancelled {
				result.Subscription.StoreSubscriptions = append(result.Subscription.StoreSubscriptions, info.Store)
			}
		}
	}

	// The database is the first irreversible internal step. The Keycloak
	// identity is deleted afterwards so that a failed database deletion can be
	// retried by the still-authenticated user.
	if err := u.repo.DeleteUserData(userID); err != nil {
		return nil, err
	}

	if err := u.admin.DeleteUser(ctx, userID.String()); err != nil {
		slog.Error("Account data was deleted but Keycloak user deletion failed",
			"error", err, "userID", userID)
		return nil, NewAccountDeletionIdentityError(err)
	}

	if u.cleaner.IsEnabled() {
		if len(result.Subscription.StoreSubscriptions) > 0 || !subscriptionStateKnown {
			// Keep the pseudonymous billing record while a store subscription
			// may still be running, but remove the personal attributes.
			if err := u.cleaner.ClearCustomerAttributes(ctx, userID.String()); err != nil {
				slog.Warn("Could not clear RevenueCat customer attributes",
					"error", err, "userID", userID)
			}
		} else if err := u.cleaner.DeleteCustomer(ctx, userID.String()); err != nil {
			slog.Warn("Could not delete RevenueCat customer",
				"error", err, "userID", userID)
		}
	}

	slog.Info("Account deleted",
		"userID", userID,
		"cancelled_subscriptions", result.Subscription.Cancelled,
		"store_subscriptions", len(result.Subscription.StoreSubscriptions))
	return result, nil
}
