package rest

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

func SetupRouter(authMiddleware AuthMiddleware, subscriptionMiddleware SubscriptionMiddleware, rateLimitMiddleware RateLimitMiddleware, trustedProxies []string, logger *slog.Logger, teamHandler TeamHandler, projectHandler ProjectHandler, timeEntryHandler TimeEntryHandler, timeEntryExportHandler TimeEntryExportHandler, syncHandler SyncHandler, weeklyStatisticsHandler WeeklyStatisticsHandler, externalIntegrationHandler ExternalIntegrationHandler, userExternalAccountHandler UserExternalAccountHandler, billingHandler *BillingHandler, publicConfigHandler *PublicConfigHandler) *gin.Engine {
	// Set Gin to release mode to disable debug logging
	gin.SetMode(gin.ReleaseMode)

	// Create router without default middleware
	router := gin.New()

	// Configure which reverse proxies may set X-Forwarded-For. ClientIP()
	// (used for request logging and rate limiting) only follows the
	// X-Forwarded-For header when the direct peer is a trusted proxy.
	if err := router.SetTrustedProxies(trustedProxies); err != nil {
		slog.Warn("Failed to set trusted proxies, falling back to Gin defaults", "error", err)
	}

	router.Use(SlogMiddleware(logger))
	router.Use(SlogRecoveryMiddleware(logger))
	router.Use(corsMiddleware())
	// Rate limiting runs after CORS so browser preflight requests are not
	// throttled, and after logging so rejected requests show up in the logs.
	// It protects every route, including the public billing status endpoint.
	router.Use(rateLimitMiddleware.HandlerFunc())

	// Billing endpoints. These are deliberately NOT behind the subscription
	// check middleware: a user without an active subscription must still be
	// able to check their subscription status, and every client polls the
	// public status endpoint to decide whether billing UI is shown at all.
	// Checkout and subscription management happen in the clients via the
	// RevenueCat SDKs, so no server-side billing action endpoints are needed.
	router.GET("/api/v1/billing/status", billingHandler.GetBillingStatus)
	// Public runtime configuration (landing page on/off, product name, legal
	// links). Outside the auth middleware because the landing page is rendered
	// for anonymous visitors, like the billing status.
	router.GET("/api/v1/public/config", publicConfigHandler.GetPublicConfig)
	billingGroup := router.Group("/api/v1")
	billingGroup.Use(authMiddleware.HandlerFunc())
	billingGroup.GET("/subscription/status", billingHandler.GetSubscriptionStatus)

	protectedGroup := router.Group("/api/v1")
	protectedGroup.Use(authMiddleware.HandlerFunc())
	protectedGroup.Use(subscriptionMiddleware.HandlerFunc())
	protectedGroup.GET("/projects", projectHandler.GetAllProjects)
	protectedGroup.POST("/projects", projectHandler.AddProject)
	protectedGroup.GET("/projects/:id", projectHandler.GetProjectById)
	protectedGroup.PUT("/projects/:id", projectHandler.UpdateProject)
	protectedGroup.POST("/projects/team", projectHandler.AssignProjectToTeam)
	protectedGroup.DELETE("/projects/:id", projectHandler.DeleteProject)
	protectedGroup.GET("/timeentries/:id", timeEntryHandler.GetTimeEntryById)
	protectedGroup.GET("/timeentries/lastopen", timeEntryHandler.GetLastOpenTimeEntry)
	protectedGroup.GET("/timeentries", timeEntryHandler.GetAllTimeEntries)
	protectedGroup.GET("/timeentries/ascsv", timeEntryExportHandler.ExportTimeEntriesToCsv)
	protectedGroup.GET("/timeentries/asxlsx", timeEntryExportHandler.ExportTimeEntriesToXls)
	protectedGroup.GET("/timeentries/asxlsxonelineperday", timeEntryExportHandler.ExportTimeEntriesToXlsOneLinePerDay)
	protectedGroup.POST("/timeentries", timeEntryHandler.AddTimeEntry)
	protectedGroup.PUT("/timeentries/:id", timeEntryHandler.UpdateTimeEntry)
	protectedGroup.DELETE("/timeentries/:id", timeEntryHandler.DeleteTimeEntry)
	protectedGroup.GET("/teams/:id", teamHandler.GetTeamById)
	protectedGroup.GET("/teams", teamHandler.GetAllTeams)
	protectedGroup.POST("/teams", teamHandler.AddTeam)
	protectedGroup.PUT("/teams/:id", teamHandler.UpdateTeam)
	protectedGroup.DELETE("/teams/:id", teamHandler.DeleteTeam)
	protectedGroup.POST("/teams/:id/users", teamHandler.AddUserToTeam)
	protectedGroup.DELETE("/teams/:id/users/:userId", teamHandler.DeleteUserFromTeam)
	protectedGroup.PUT("/teams/:id/users/:userId/roles", teamHandler.UpdateUserRolesInTeam)
	protectedGroup.GET("/sync/changed/:sinceChangeLogEntry", syncHandler.GetChangedEntries)
	protectedGroup.POST("/sync/changed", syncHandler.SendLocallyChangedEntries)
	protectedGroup.GET("/weeklystatistics/:week/:year", weeklyStatisticsHandler.GetWeeklyStatistics)
	protectedGroup.GET("/currentweeknumber", weeklyStatisticsHandler.GetCurrentWeekNumber)

	// User external accounts endpoints
	protectedGroup.POST("/user/external-accounts", userExternalAccountHandler.CreateAccount)
	protectedGroup.GET("/user/external-accounts", userExternalAccountHandler.GetAccounts)
	protectedGroup.GET("/user/external-accounts/provider/:provider", userExternalAccountHandler.GetAccountsByProvider)
	protectedGroup.PUT("/user/external-accounts/:accountId", userExternalAccountHandler.UpdateAccount)
	protectedGroup.DELETE("/user/external-accounts/:accountId", userExternalAccountHandler.DeleteAccount)
	protectedGroup.POST("/user/external-accounts/:accountId/test", userExternalAccountHandler.TestAccount)

	// External integration endpoints
	protectedGroup.POST("/projects/:id/external/connect", externalIntegrationHandler.ConnectProjectToAccount)
	protectedGroup.DELETE("/projects/:id/external/disconnect", externalIntegrationHandler.DisconnectProject)
	protectedGroup.GET("/projects/:id/descriptions/suggest", externalIntegrationHandler.GetDescriptionSuggestions)
	protectedGroup.GET("/projects/:id/issues/resolve", externalIntegrationHandler.ResolveIssue)
	protectedGroup.POST("/projects/:id/external/sync", externalIntegrationHandler.SyncProjectIssues)
	protectedGroup.POST("/external/resolve-pending", externalIntegrationHandler.ResolvePendingReferences)
	protectedGroup.GET("/external/issues/:id", externalIntegrationHandler.GetExternalIssue)

	return router
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
