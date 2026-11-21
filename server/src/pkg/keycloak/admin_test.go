package keycloak

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminClient_DeleteUser(t *testing.T) {
	var tokenRequests atomic.Int32
	var deletedUserID string
	var authorizationHeader string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/realms/timeasy/protocol/openid-connect/token":
			tokenRequests.Add(1)
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "client_credentials", r.Form.Get("grant_type"))
			assert.Equal(t, "timeasy-server-admin", r.Form.Get("client_id"))
			assert.Equal(t, "secret", r.Form.Get("client_secret"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"token-1","expires_in":300}`))
		case "/admin/realms/timeasy/users/user-1":
			assert.Equal(t, http.MethodDelete, r.Method)
			authorizationHeader = r.Header.Get("Authorization")
			deletedUserID = "user-1"
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client := NewAdminClient(Config{
		BaseURL:      server.URL,
		Realm:        "timeasy",
		ClientID:     "timeasy-server-admin",
		ClientSecret: "secret",
		// Keep the cached token valid for the whole test.
		Now: func() time.Time { return time.Unix(0, 0) },
	})

	require.True(t, client.Enabled())
	require.NoError(t, client.DeleteUser(context.Background(), "user-1"))
	assert.Equal(t, "user-1", deletedUserID)
	assert.Equal(t, "Bearer token-1", authorizationHeader)
	assert.Equal(t, int32(1), tokenRequests.Load())

	// A second deletion reuses the cached token.
	require.NoError(t, client.DeleteUser(context.Background(), "user-1"))
	assert.Equal(t, int32(1), tokenRequests.Load())
}

func TestAdminClient_DeleteUserNotFoundIsSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/realms/timeasy/protocol/openid-connect/token" {
			_, _ = w.Write([]byte(`{"access_token":"token-1","expires_in":300}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client := NewAdminClient(Config{
		BaseURL:      server.URL,
		Realm:        "timeasy",
		ClientID:     "timeasy-server-admin",
		ClientSecret: "secret",
	})

	require.NoError(t, client.DeleteUser(context.Background(), "missing"))
}

func TestAdminClient_DeleteUserFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/realms/timeasy/protocol/openid-connect/token" {
			_, _ = w.Write([]byte(`{"access_token":"token-1","expires_in":300}`))
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"forbidden"}`))
	}))
	defer server.Close()

	client := NewAdminClient(Config{
		BaseURL:      server.URL,
		Realm:        "timeasy",
		ClientID:     "timeasy-server-admin",
		ClientSecret: "secret",
	})

	err := client.DeleteUser(context.Background(), "user-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "403")
	assert.Contains(t, err.Error(), "forbidden")
}

func TestAdminClient_TokenError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized_client"}`))
	}))
	defer server.Close()

	client := NewAdminClient(Config{
		BaseURL:      server.URL,
		Realm:        "timeasy",
		ClientID:     "timeasy-server-admin",
		ClientSecret: "secret",
	})

	err := client.DeleteUser(context.Background(), "user-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "401")
}

func TestAdminClient_DisabledWithoutCredentials(t *testing.T) {
	client := NewAdminClient(Config{BaseURL: "http://localhost:8180", Realm: "timeasy"})
	assert.False(t, client.Enabled())
	assert.ErrorIs(t, client.DeleteUser(context.Background(), "user-1"), ErrNotConfigured)

	client = NewAdminClient(Config{
		BaseURL:  "http://localhost:8180",
		Realm:    "timeasy",
		ClientID: "timeasy-server-admin",
	})
	assert.False(t, client.Enabled())
}
