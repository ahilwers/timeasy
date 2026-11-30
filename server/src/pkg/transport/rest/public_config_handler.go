package rest

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// PublicConfigHandler exposes the runtime settings the web client needs before
// login. Like the billing status it is public and deliberately outside the
// auth and subscription middleware: the public landing page is rendered for
// anonymous visitors.
//
// Everything defaults to "off"/empty, so a self-hosted instance behaves exactly
// like a build without a public landing page and never shows the hosted
// service's branding, pricing links or legal pages.
type PublicConfigHandler struct {
	landingEnabled bool
	productName    string
	legalBaseURL   string
}

func NewPublicConfigHandler(landingEnabled bool, productName string, legalBaseURL string) *PublicConfigHandler {
	return &PublicConfigHandler{
		landingEnabled: landingEnabled,
		productName:    strings.TrimSpace(productName),
		legalBaseURL:   strings.TrimRight(strings.TrimSpace(legalBaseURL), "/"),
	}
}

// GetPublicConfig returns the public runtime configuration of this instance.
// The landing section is always present; its optional fields are only sent when
// they are configured and the landing page is enabled.
// GET /api/v1/public/config
func (h *PublicConfigHandler) GetPublicConfig(c *gin.Context) {
	landing := gin.H{"enabled": h.landingEnabled}
	if h.landingEnabled {
		if h.productName != "" {
			landing["productName"] = h.productName
		}
		if h.legalBaseURL != "" {
			landing["legalBaseUrl"] = h.legalBaseURL
		}
	}
	c.JSON(http.StatusOK, gin.H{"landing": landing})
}
