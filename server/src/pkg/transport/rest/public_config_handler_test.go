package rest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func getPublicConfig(t *testing.T, landingEnabled bool, productName string, legalBaseURL string) map[string]any {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := NewPublicConfigHandler(landingEnabled, productName, legalBaseURL)
	router.GET("/api/v1/public/config", handler.GetPublicConfig)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/public/config", nil)
	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusOK, response.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	landing, ok := body["landing"].(map[string]any)
	require.True(t, ok, "response must contain a landing object")
	return landing
}

func TestGetPublicConfig_DisabledByDefault(t *testing.T) {
	landing := getPublicConfig(t, false, "timeasy", "https://timeasy.org")

	assert.Equal(t, false, landing["enabled"])
	assert.NotContains(t, landing, "productName")
	assert.NotContains(t, landing, "legalBaseUrl")
}

func TestGetPublicConfig_EnabledIncludesConfiguredValues(t *testing.T) {
	landing := getPublicConfig(t, true, " timeasy ", "https://timeasy.org/")

	assert.Equal(t, true, landing["enabled"])
	assert.Equal(t, "timeasy", landing["productName"])
	assert.Equal(t, "https://timeasy.org", landing["legalBaseUrl"])
}

func TestGetPublicConfig_EnabledOmitsEmptyValues(t *testing.T) {
	landing := getPublicConfig(t, true, "", "")

	assert.Equal(t, true, landing["enabled"])
	assert.NotContains(t, landing, "productName")
	assert.NotContains(t, landing, "legalBaseUrl")
}
