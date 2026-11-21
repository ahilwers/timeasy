package subscription

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testCustomerPath = "/v2/projects/" + testProjectID + "/customers/" + testUserID

func TestListSubscriptions_FiltersNonRenewingAndNonAccess(t *testing.T) {
	fake := newFakeRevenueCat(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, testCustomerPath+"/subscriptions", r.URL.Path)
		writeJSON(w, http.StatusOK, map[string]any{
			"items": []map[string]any{
				{
					"id": "sub-web", "store": "paddle", "gives_access": true,
					"auto_renewal_status": "will_renew", "management_url": "https://paddle.example/manage",
					"current_period_ends_at": 1_700_000_000_000,
				},
				{
					"id": "sub-store", "store": "app_store", "gives_access": true,
					"auto_renewal_status": "will_renew", "management_url": "https://apps.apple.com/account/subscriptions",
				},
				{
					"id": "sub-cancelled", "store": "app_store", "gives_access": true,
					"auto_renewal_status": "will_not_renew",
				},
				{
					"id": "sub-expired", "store": "play_store", "gives_access": false,
					"auto_renewal_status": "will_renew",
				},
			},
		})
	})
	checker := newTestChecker(fake.baseURL(), newFakeClock())

	subscriptions, err := checker.ListSubscriptions(context.Background(), testUserID)
	require.NoError(t, err)
	require.Len(t, subscriptions, 2)

	assert.Equal(t, "paddle", subscriptions[0].Store)
	assert.True(t, subscriptions[0].WillBeCancelled)
	assert.Equal(t, "https://paddle.example/manage", subscriptions[0].ManagementURL)
	require.NotNil(t, subscriptions[0].EndsAt)
	assert.Equal(t, int64(1_700_000_000_000), subscriptions[0].EndsAt.UnixMilli())

	assert.Equal(t, "app_store", subscriptions[1].Store)
	assert.False(t, subscriptions[1].WillBeCancelled)
}

func TestListSubscriptions_NotFoundIsEmpty(t *testing.T) {
	fake := newFakeRevenueCat(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	checker := newTestChecker(fake.baseURL(), newFakeClock())

	subscriptions, err := checker.ListSubscriptions(context.Background(), testUserID)
	require.NoError(t, err)
	assert.Empty(t, subscriptions)
}

func TestCancelWebSubscriptions_CancelsOnlyWebSubscriptions(t *testing.T) {
	cancelled := make([]string, 0)
	fake := newFakeRevenueCat(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == testCustomerPath+"/subscriptions":
			writeJSON(w, http.StatusOK, map[string]any{
				"items": []map[string]any{
					{"id": "sub-web", "store": "paddle", "gives_access": true, "auto_renewal_status": "will_renew"},
					{"id": "sub-rc", "store": "rc_billing", "gives_access": true, "auto_renewal_status": "will_renew"},
					{"id": "sub-store", "store": "app_store", "gives_access": true, "auto_renewal_status": "will_renew"},
					{"id": "sub-cancelled", "store": "paddle", "gives_access": true, "auto_renewal_status": "will_not_renew"},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v2/projects/"+testProjectID+"/subscriptions/sub-web/actions/cancel":
			cancelled = append(cancelled, "sub-web")
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/v2/projects/"+testProjectID+"/subscriptions/sub-rc/actions/cancel":
			cancelled = append(cancelled, "sub-rc")
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	checker := newTestChecker(fake.baseURL(), newFakeClock())

	count, err := checker.CancelWebSubscriptions(context.Background(), testUserID)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	assert.ElementsMatch(t, []string{"sub-web", "sub-rc"}, cancelled)
}

func TestCancelWebSubscriptions_ReportsFailuresButKeepsGoing(t *testing.T) {
	fake := newFakeRevenueCat(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == testCustomerPath+"/subscriptions":
			writeJSON(w, http.StatusOK, map[string]any{
				"items": []map[string]any{
					{"id": "sub-1", "store": "paddle", "gives_access": true, "auto_renewal_status": "will_renew"},
					{"id": "sub-2", "store": "paddle", "gives_access": true, "auto_renewal_status": "will_renew"},
				},
			})
		case r.URL.Path == "/v2/projects/"+testProjectID+"/subscriptions/sub-1/actions/cancel":
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusUnprocessableEntity)
		}
	})
	checker := newTestChecker(fake.baseURL(), newFakeClock())

	count, err := checker.CancelWebSubscriptions(context.Background(), testUserID)
	assert.Equal(t, 1, count)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sub-2")
}

func TestDeleteCustomer(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		fake := newFakeRevenueCat(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodDelete, r.Method)
			assert.Equal(t, testCustomerPath, r.URL.Path)
			w.WriteHeader(http.StatusOK)
		})
		checker := newTestChecker(fake.baseURL(), newFakeClock())
		require.NoError(t, checker.DeleteCustomer(context.Background(), testUserID))
	})

	t.Run("not found is success", func(t *testing.T) {
		fake := newFakeRevenueCat(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})
		checker := newTestChecker(fake.baseURL(), newFakeClock())
		require.NoError(t, checker.DeleteCustomer(context.Background(), testUserID))
	})

	t.Run("server error", func(t *testing.T) {
		fake := newFakeRevenueCat(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		checker := newTestChecker(fake.baseURL(), newFakeClock())
		require.Error(t, checker.DeleteCustomer(context.Background(), testUserID))
	})
}

func TestClearCustomerAttributes_SendsNullValues(t *testing.T) {
	fake := newFakeRevenueCat(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, testCustomerPath+"/attributes", r.URL.Path)

		var body struct {
			Attributes []struct {
				Name  string  `json:"name"`
				Value *string `json:"value"`
			} `json:"attributes"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Len(t, body.Attributes, 2)
		assert.Equal(t, "$email", body.Attributes[0].Name)
		assert.Nil(t, body.Attributes[0].Value)
		assert.Equal(t, "$displayName", body.Attributes[1].Name)
		assert.Nil(t, body.Attributes[1].Value)

		w.WriteHeader(http.StatusOK)
	})
	checker := newTestChecker(fake.baseURL(), newFakeClock())
	require.NoError(t, checker.ClearCustomerAttributes(context.Background(), testUserID))
}

func TestSubscriptionEnd_FallsBackToCurrentPeriod(t *testing.T) {
	timestamp := int64(1_700_000_000_000)
	end := subscriptionEnd(revenueCatSubscription{CurrentPeriodEndsAt: &timestamp})
	require.NotNil(t, end)
	assert.Equal(t, time.UnixMilli(timestamp).UTC(), *end)
	assert.Nil(t, subscriptionEnd(revenueCatSubscription{}))
}
