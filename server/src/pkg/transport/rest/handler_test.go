package rest

import (
	"context"
	"encoding/json"
	"log"
	"log/slog"
	"os"
	"testing"
	"time"
	"timeasy-server/pkg/database/postgresql"
	"timeasy-server/pkg/external"
	"timeasy-server/pkg/keycloak"
	"timeasy-server/pkg/subscription"
	"timeasy-server/pkg/test"
	"timeasy-server/pkg/usecase"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestMain(m *testing.M) {
	log.Println("Testmain")

	pool, resource := test.SetupDatabase()
	code := m.Run()
	test.TeardownDatabase(pool, resource)

	os.Exit(code)
}

type tokenVerifierMock struct {
	mock.Mock
}

func (m *tokenVerifierMock) VerifyToken(c *gin.Context) (AuthToken, error) {
	args := m.Called(c)
	return args.Get(0).(AuthToken), args.Error(1)
}

type authTokenMock struct {
	mock.Mock
}

func (t *authTokenMock) GetUserId() (uuid.UUID, error) {
	args := t.Called()
	return args.Get(0).(uuid.UUID), args.Error(1)
}

func (t *authTokenMock) GetRoles() ([]string, error) {
	args := t.Called()
	return args.Get(0).([]string), args.Error(1)
}

func (t *authTokenMock) HasRole(role string) (bool, error) {
	args := t.Called(role)
	return args.Get(0).(bool), args.Error(1)
}

func (t *authTokenMock) GetAuthTime() (time.Time, error) {
	args := t.Called()
	return args.Get(0).(time.Time), args.Error(1)
}

// fakeAccountAdmin is an enabled Keycloak admin client for handler tests.
type fakeAccountAdmin struct {
	enabled bool
	err     error
	deleted []string
}

func newFakeAccountAdmin() *fakeAccountAdmin {
	return &fakeAccountAdmin{enabled: true}
}

func (f *fakeAccountAdmin) Enabled() bool { return f.enabled }

func (f *fakeAccountAdmin) DeleteUser(_ context.Context, userID string) error {
	f.deleted = append(f.deleted, userID)
	return f.err
}

type HandlerTest struct {
	ProjectUsecase          usecase.ProjectUsecase
	TimeEntryUsecase        usecase.TimeEntryUsecase
	TeamUsecase             usecase.TeamUsecase
	SyncUsecase             usecase.SyncUsecase
	WeeklyStatisticsUsecase *usecase.WeeklyStatisticsUsecase
	AccountUsecase          usecase.AccountUsecase
	ProjectHandler          ProjectHandler
	TimeEntryHandler        TimeEntryHandler
	TeamHandler             TeamHandler
	SyncHandler             SyncHandler
	WeeklyStatisticsHandler WeeklyStatisticsHandler
	TimeEntryExportHandler  TimeEntryExportHandler
	AccountHandler          *AccountHandler
	Router                  *gin.Engine
	tokenVerifier           TokenVerifier
	accountAdmin            keycloak.AdminClient
	subscriptionChecker     subscription.Checker
}

type ErrorResult struct {
	Error string
}

func NewHandlerTest(tokenVerifier TokenVerifier) *HandlerTest {
	return &HandlerTest{
		tokenVerifier:       tokenVerifier,
		accountAdmin:        newFakeAccountAdmin(),
		subscriptionChecker: subscription.NewNoopChecker(),
	}
}

func (t *HandlerTest) SetupTest(tb testing.TB) func(tb testing.TB) {
	tearDown := test.SetupTest(tb)
	t.initUsecases()
	t.initHandlers()
	return tearDown
}

func (t *HandlerTest) initUsecases() {
	teamRepo := postgresql.NewPostgreSQLTeamRepository(test.Database.DB)
	changelogRepo := postgresql.NewPostgreSQLChangelogRepository(test.Database.DB)
	t.TeamUsecase = usecase.NewTeamUsecase(teamRepo, changelogRepo)

	projectRepo := postgresql.NewPostgreSQLProjectRepository(test.Database.DB, teamRepo)
	timeEntryRepo := postgresql.NewPostgreSQLTimeEntryRepository(test.Database.DB)
	t.ProjectUsecase = usecase.NewProjectUsecase(projectRepo, t.TeamUsecase, changelogRepo, timeEntryRepo)

	// Create external integration usecase for testing
	externalIntegrationUsecase := usecase.NewExternalIntegrationUseCase(
		nil, // externalConnRepo - not needed for handler tests
		nil, // externalIssueRepo - not needed for handler tests
		nil, // userAccountRepo - not needed for handler tests
		timeEntryRepo,
		projectRepo,
		nil, // providerFactory - not needed for handler tests
		t.TeamUsecase,
	)

	t.TimeEntryUsecase = usecase.NewTimeEntryUsecase(timeEntryRepo, t.ProjectUsecase, changelogRepo, externalIntegrationUsecase)

	syncRepo := postgresql.NewPostgreSQLSyncRepository(test.Database.DB)
	t.SyncUsecase = usecase.NewSyncUsecase(syncRepo, changelogRepo, projectRepo, timeEntryRepo, externalIntegrationUsecase)

	t.WeeklyStatisticsUsecase = usecase.NewWeeklyStatisticsUsecase(t.TimeEntryUsecase)

	accountRepository := postgresql.NewPostgreSQLAccountRepository(test.Database.DB)
	t.AccountUsecase = usecase.NewAccountUsecase(accountRepository, subscription.NewNoopAccountCleaner(), t.accountAdmin)

}

func (t *HandlerTest) initHandlers() {
	authMiddleware := NewJwtAuthMiddleware(t.tokenVerifier)

	externalConnectionRepo := postgresql.NewPostgreSQLExternalConnectionRepository(test.Database.DB)
	t.ProjectHandler = NewProjectHandler(t.tokenVerifier, t.ProjectUsecase, t.TeamUsecase, externalConnectionRepo)

	t.TimeEntryHandler = NewTimeEntryHandler(t.tokenVerifier, t.TimeEntryUsecase)
	t.TeamHandler = NewTeamHandler(t.tokenVerifier, t.TeamUsecase)
	t.SyncHandler = NewSyncHandler(t.tokenVerifier, t.SyncUsecase)
	t.WeeklyStatisticsHandler = NewWeeklyStatisticsHandler(t.tokenVerifier, t.WeeklyStatisticsUsecase, t.ProjectUsecase)
	t.TimeEntryExportHandler = NewTimeEntryExportHandler(t.tokenVerifier, t.TimeEntryUsecase)

	externalIssueRepo := postgresql.NewPostgreSQLExternalIssueRepository(test.Database.DB)
	userExternalAccountRepo := postgresql.NewPostgreSQLUserExternalAccountRepository(test.Database.DB)
	timeEntryRepo := postgresql.NewPostgreSQLTimeEntryRepository(test.Database.DB)
	projectRepo := postgresql.NewPostgreSQLProjectRepository(test.Database.DB, postgresql.NewPostgreSQLTeamRepository(test.Database.DB))

	providerFactory := &external.ProviderFactory{}

	externalIntegrationUsecase := usecase.NewExternalIntegrationUseCase(
		externalConnectionRepo,
		externalIssueRepo,
		userExternalAccountRepo,
		timeEntryRepo,
		projectRepo,
		providerFactory,
		t.TeamUsecase)
	userExternalAccountUsecase := usecase.NewUserExternalAccountUseCase(userExternalAccountRepo, providerFactory)

	externalIntegrationHandler := NewExternalIntegrationHandler(t.tokenVerifier, externalIntegrationUsecase)
	userExternalAccountHandler := NewUserExternalAccountHandler(t.tokenVerifier, userExternalAccountUsecase)

	// Use the noop subscription checker in tests (allows all requests)
	subscriptionMiddleware := NewSubscriptionCheckMiddleware(t.subscriptionChecker)
	billingHandler := NewBillingHandler(subscription.NewNoopChecker(), "")
	t.AccountHandler = NewAccountHandler(t.AccountUsecase)

	// Rate limiting and trusted proxies are disabled in these tests so they
	// cannot interfere with the assertion of specific HTTP status codes.
	rateLimitMiddleware := NewNoopRateLimitMiddleware()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	t.Router = SetupRouter(authMiddleware, subscriptionMiddleware, rateLimitMiddleware, nil, logger, t.TeamHandler, t.ProjectHandler, t.TimeEntryHandler, t.TimeEntryExportHandler, t.SyncHandler, t.WeeklyStatisticsHandler, externalIntegrationHandler, userExternalAccountHandler, billingHandler, t.AccountHandler)
}

func AssertErrorMessageEquals(t *testing.T, responseBody []byte, expectedMessage string) {
	actualMessage := GetErrorMessageFromResponse(t, responseBody)
	assert.Equal(t, expectedMessage, actualMessage)
}

func GetErrorMessageFromResponse(t *testing.T, responseBody []byte) string {
	var errorResult ErrorResult
	err := json.Unmarshal(responseBody, &errorResult)
	assert.Nil(t, err)
	return errorResult.Error
}
