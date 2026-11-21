package subscription

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SubscriptionInfo describes an active subscription of a customer. It is
// returned by the account deletion info endpoint so clients can warn the user
// before the account is removed.
type SubscriptionInfo struct {
	// Store is the RevenueCat store identifier, e.g. app_store, play_store,
	// paddle, rc_billing or stripe.
	Store string `json:"store"`
	// WillBeCancelled is true when the server cancels the subscription as part
	// of the account deletion (RevenueCat Billing / web purchases).
	WillBeCancelled bool `json:"willBeCancelled"`
	// ManagementURL points to the store's subscription management page. It is
	// empty when RevenueCat does not provide one.
	ManagementURL string `json:"managementUrl,omitempty"`
	// EndsAt is the end of the current billing period, if known.
	EndsAt *time.Time `json:"endsAt,omitempty"`
}

// AccountCleaner handles the billing side of an account deletion. Store
// subscriptions (App Store / Google Play) cannot be cancelled by a third
// party; RevenueCat Billing (web) subscriptions can.
type AccountCleaner interface {
	IsEnabled() bool
	// ListSubscriptions returns the customer's active subscriptions that still
	// renew. Cancelled subscriptions that merely run until the end of their
	// period are omitted.
	ListSubscriptions(ctx context.Context, userID string) ([]SubscriptionInfo, error)
	// CancelWebSubscriptions cancels every active web subscription and returns
	// how many were cancelled. A non-nil error reports subscriptions that could
	// not be cancelled; callers must not block the deletion because of it.
	CancelWebSubscriptions(ctx context.Context, userID string) (int, error)
	// DeleteCustomer requests deletion of the RevenueCat customer record. The
	// deletion is asynchronous on RevenueCat's side; 404 is treated as success.
	DeleteCustomer(ctx context.Context, userID string) error
	// ClearCustomerAttributes removes personally identifiable attributes from
	// the customer record while keeping the pseudonymous billing data.
	ClearCustomerAttributes(ctx context.Context, userID string) error
}

// NoopAccountCleaner is used on self-hosted instances without billing.
type NoopAccountCleaner struct{}

func NewNoopAccountCleaner() *NoopAccountCleaner {
	return &NoopAccountCleaner{}
}

func (NoopAccountCleaner) IsEnabled() bool { return false }

func (NoopAccountCleaner) ListSubscriptions(context.Context, string) ([]SubscriptionInfo, error) {
	return nil, nil
}

func (NoopAccountCleaner) CancelWebSubscriptions(context.Context, string) (int, error) {
	return 0, nil
}

func (NoopAccountCleaner) DeleteCustomer(context.Context, string) error { return nil }

func (NoopAccountCleaner) ClearCustomerAttributes(context.Context, string) error { return nil }

type revenueCatSubscriptionList struct {
	Items []revenueCatSubscription `json:"items"`
}

type revenueCatSubscription struct {
	ID                  string `json:"id"`
	Store               string `json:"store"`
	Status              string `json:"status"`
	AutoRenewalStatus   string `json:"auto_renewal_status"`
	GivesAccess         bool   `json:"gives_access"`
	ManagementURL       string `json:"management_url"`
	CurrentPeriodEndsAt *int64 `json:"current_period_ends_at"`
	EndsAt              *int64 `json:"ends_at"`
}

func (c *RevenueCatChecker) IsEnabled() bool { return true }

func (c *RevenueCatChecker) ListSubscriptions(ctx context.Context, userID string) ([]SubscriptionInfo, error) {
	subscriptions, err := c.listSubscriptions(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := make([]SubscriptionInfo, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		if !subscription.GivesAccess || !willRenew(subscription.AutoRenewalStatus) {
			continue
		}
		info := SubscriptionInfo{
			Store:           subscription.Store,
			WillBeCancelled: isWebBillingStore(subscription.Store),
			ManagementURL:   subscription.ManagementURL,
			EndsAt:          subscriptionEnd(subscription),
		}
		result = append(result, info)
	}
	return result, nil
}

func (c *RevenueCatChecker) CancelWebSubscriptions(ctx context.Context, userID string) (int, error) {
	subscriptions, err := c.listSubscriptions(ctx, userID)
	if err != nil {
		return 0, err
	}

	cancelled := 0
	failures := make([]string, 0)
	for _, subscription := range subscriptions {
		if !isWebBillingStore(subscription.Store) ||
			!subscription.GivesAccess ||
			!willRenew(subscription.AutoRenewalStatus) {
			continue
		}
		path := "/projects/" + url.PathEscape(c.projectID) +
			"/subscriptions/" + url.PathEscape(subscription.ID) + "/actions/cancel"
		status, requestErr := c.doJSONWithBody(ctx, http.MethodPost, path, nil, nil)
		if requestErr != nil {
			failures = append(failures, requestErr.Error())
			continue
		}
		switch status {
		case http.StatusOK, http.StatusNoContent:
			cancelled++
			slog.Info("Cancelled web subscription for account deletion",
				"userID", userID, "subscriptionID", subscription.ID, "store", subscription.Store)
		default:
			failures = append(failures, fmt.Sprintf("subscription %s: status %d", subscription.ID, status))
		}
	}
	if len(failures) > 0 {
		return cancelled, fmt.Errorf("could not cancel %d subscription(s): %s",
			len(failures), strings.Join(failures, "; "))
	}
	return cancelled, nil
}

func (c *RevenueCatChecker) DeleteCustomer(ctx context.Context, userID string) error {
	path := "/projects/" + url.PathEscape(c.projectID) + "/customers/" + url.PathEscape(userID)
	status, err := c.doJSONWithBody(ctx, http.MethodDelete, path, nil, nil)
	if err != nil {
		return err
	}
	// RevenueCat deletes the customer asynchronously; a 404 means it is
	// already gone, which is exactly what we want.
	if status == http.StatusOK || status == http.StatusNoContent || status == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("revenuecat customer deletion failed with status %d", status)
}

func (c *RevenueCatChecker) ClearCustomerAttributes(ctx context.Context, userID string) error {
	path := "/projects/" + url.PathEscape(c.projectID) + "/customers/" + url.PathEscape(userID) + "/attributes"
	body := map[string]any{
		"attributes": []map[string]any{
			{"name": "$email", "value": nil},
			{"name": "$displayName", "value": nil},
		},
	}
	status, err := c.doJSONWithBody(ctx, http.MethodPost, path, body, nil)
	if err != nil {
		return err
	}
	if status == http.StatusOK || status == http.StatusNoContent || status == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("revenuecat attribute cleanup failed with status %d", status)
}

func (c *RevenueCatChecker) listSubscriptions(ctx context.Context, userID string) ([]revenueCatSubscription, error) {
	path := "/projects/" + url.PathEscape(c.projectID) + "/customers/" + url.PathEscape(userID) + "/subscriptions"
	var response revenueCatSubscriptionList
	status, err := c.doJSON(ctx, http.MethodGet, path, &response)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
		return response.Items, nil
	case http.StatusNotFound:
		return nil, nil
	default:
		return nil, fmt.Errorf("revenuecat subscription lookup failed with status %d", status)
	}
}

func willRenew(autoRenewalStatus string) bool {
	// An empty value means older responses or a provider that does not report
	// the field; treat it as "still renewing" so the user is warned.
	return autoRenewalStatus == "" || autoRenewalStatus == "will_renew"
}

func subscriptionEnd(subscription revenueCatSubscription) *time.Time {
	timestamp := subscription.EndsAt
	if timestamp == nil {
		timestamp = subscription.CurrentPeriodEndsAt
	}
	if timestamp == nil {
		return nil
	}
	end := time.UnixMilli(*timestamp).UTC()
	return &end
}

func isWebBillingStore(store string) bool {
	switch store {
	case "rc_billing", "paddle", "stripe", "web_billing":
		return true
	default:
		return false
	}
}

// doJSONWithBody performs an authenticated RevenueCat API request, optionally
// with a JSON request body. It returns the HTTP status code; a non-nil error
// means a transport-level failure.
func (c *RevenueCatChecker) doJSONWithBody(ctx context.Context, method, path string, body any, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, fmt.Errorf("failed to encode revenuecat request body: %w", err)
		}
		reader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return 0, fmt.Errorf("failed to create revenuecat request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("revenuecat request failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("failed to read revenuecat response: %w", err)
	}
	// Error responses are evaluated by their status code alone, so an HTML
	// error page from a proxy must not turn into a decode error.
	if out != nil && resp.StatusCode >= 200 && resp.StatusCode < 300 && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return resp.StatusCode, fmt.Errorf("failed to decode revenuecat response (status %d, body %.120q): %w", resp.StatusCode, data, err)
		}
	}
	return resp.StatusCode, nil
}
