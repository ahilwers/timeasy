// Package keycloak contains the small subset of the Keycloak Admin REST API
// that the timeasy server needs. Access tokens are still verified locally
// against the realm's JWKS; the admin API is only used for account deletion.
package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ErrNotConfigured is returned when the admin client was created without
// credentials. Callers should report account deletion as unavailable then.
var ErrNotConfigured = errors.New("keycloak admin client is not configured")

// AdminClient deletes users from Keycloak. It needs a confidential client with
// a service account that has the realm-management role "manage-users".
type AdminClient interface {
	// Enabled reports whether the client has credentials and can delete users.
	Enabled() bool

	// DeleteUser permanently deletes the user and all of their sessions.
	// A user that is already gone (404) is treated as success so that retries
	// after a partial failure are idempotent.
	DeleteUser(ctx context.Context, userID string) error
}

type Config struct {
	// BaseURL is the Keycloak base URL, e.g. http://localhost:8180.
	BaseURL string
	Realm   string
	// ClientID and ClientSecret identify the confidential client with the
	// service account used for the Admin API. Empty values disable the client.
	ClientID     string
	ClientSecret string
	// HTTPClient overrides the HTTP client (used in tests).
	HTTPClient *http.Client
	// Now overrides the clock (used in tests).
	Now func() time.Time
}

type adminClient struct {
	baseURL      string
	realm        string
	clientID     string
	clientSecret string
	httpClient   *http.Client
	now          func() time.Time

	mutex     sync.Mutex
	token     string
	expiresAt time.Time
}

type disabledAdminClient struct{}

func NewAdminClient(cfg Config) AdminClient {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	realm := strings.TrimSpace(cfg.Realm)
	clientID := strings.TrimSpace(cfg.ClientID)
	clientSecret := strings.TrimSpace(cfg.ClientSecret)
	if baseURL == "" || realm == "" || clientID == "" || clientSecret == "" {
		return disabledAdminClient{}
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &adminClient{
		baseURL:      baseURL,
		realm:        realm,
		clientID:     clientID,
		clientSecret: clientSecret,
		httpClient:   httpClient,
		now:          now,
	}
}

func (disabledAdminClient) Enabled() bool {
	return false
}

func (disabledAdminClient) DeleteUser(context.Context, string) error {
	return ErrNotConfigured
}

func (c *adminClient) Enabled() bool {
	return true
}

func (c *adminClient) DeleteUser(ctx context.Context, userID string) error {
	token, err := c.accessToken(ctx)
	if err != nil {
		return err
	}

	endpoint := fmt.Sprintf("%s/admin/realms/%s/users/%s",
		c.baseURL, url.PathEscape(c.realm), url.PathEscape(userID))
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return fmt.Errorf("failed to create keycloak user deletion request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)

	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("keycloak user deletion failed: %w", err)
	}
	defer response.Body.Close()

	// 404 means the user is already gone. Treat it as success so a retry after
	// a partial failure completes instead of failing forever.
	if response.StatusCode == http.StatusNoContent ||
		response.StatusCode == http.StatusOK ||
		response.StatusCode == http.StatusNotFound {
		return nil
	}

	body, _ := io.ReadAll(io.LimitReader(response.Body, 8<<10))
	message := strings.TrimSpace(string(body))
	if message == "" {
		return fmt.Errorf("keycloak user deletion failed with status %d", response.StatusCode)
	}
	return fmt.Errorf("keycloak user deletion failed with status %d: %s", response.StatusCode, message)
}

// accessToken returns a cached service account token, requesting a new one when
// it is missing or about to expire. The mutex also serializes concurrent
// deletions, which is fine because they are rare.
func (c *adminClient) accessToken(ctx context.Context) (string, error) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if c.token != "" && c.now().Before(c.expiresAt) {
		return c.token, nil
	}

	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", c.clientID)
	form.Set("client_secret", c.clientSecret)

	endpoint := fmt.Sprintf("%s/realms/%s/protocol/openid-connect/token",
		c.baseURL, url.PathEscape(c.realm))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint,
		strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("failed to create keycloak token request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("keycloak token request failed: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("failed to read keycloak token response: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("keycloak token request failed with status %d: %s",
			response.StatusCode, strings.TrimSpace(string(body)))
	}

	var tokenResponse struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokenResponse); err != nil {
		return "", fmt.Errorf("failed to decode keycloak token response: %w", err)
	}
	if tokenResponse.AccessToken == "" {
		return "", errors.New("keycloak token response did not contain an access token")
	}

	lifetime := time.Duration(tokenResponse.ExpiresIn) * time.Second
	// Refresh a little before the reported expiry so a request never uses a
	// token that expires while it is in flight.
	refreshMargin := 30 * time.Second
	if lifetime <= 2*refreshMargin {
		refreshMargin = lifetime / 2
	}
	c.token = tokenResponse.AccessToken
	c.expiresAt = c.now().Add(lifetime - refreshMargin)
	return c.token, nil
}
