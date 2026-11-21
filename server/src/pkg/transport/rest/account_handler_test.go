package rest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofrs/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"timeasy-server/pkg/domain/model"
	"timeasy-server/pkg/subscription"
	"timeasy-server/pkg/test"
)

// denyChecker is a subscription checker that rejects every request. It is used
// to prove that account deletion stays reachable without an active
// subscription.
type denyChecker struct{}

func (denyChecker) IsEnabled() bool { return true }

func (denyChecker) CheckSubscription(context.Context, string) (bool, error) {
	return false, nil
}

func (denyChecker) RefreshSubscription(context.Context, string) (bool, error) {
	return false, nil
}

type accountTestContext struct {
	handlerTest *HandlerTest
	token       *authTokenMock
	admin       *fakeAccountAdmin
	teardown    func(testing.TB)
}

func newAccountTest(t *testing.T, userId uuid.UUID) *accountTestContext {
	t.Helper()
	token := &authTokenMock{}
	token.On("GetUserId").Return(userId, nil)
	token.On("HasRole", model.RoleUser).Return(true, nil)
	token.On("HasRole", model.RoleAdmin).Return(false, nil)
	token.On("GetAuthTime").Return(time.Now(), nil)

	verifier := &tokenVerifierMock{}
	verifier.On("VerifyToken", mock.Anything).Return(token, nil)

	handlerTest := NewHandlerTest(verifier)
	admin := handlerTest.accountAdmin.(*fakeAccountAdmin)
	teardown := handlerTest.SetupTest(t)
	return &accountTestContext{
		handlerTest: handlerTest,
		token:       token,
		admin:       admin,
		teardown:    teardown,
	}
}

func deleteAccountRequest(handlerTest *HandlerTest, confirmation string) *httptest.ResponseRecorder {
	body := "{}"
	if confirmation != "" {
		body = fmt.Sprintf(`{"confirmation":%q}`, confirmation)
	}
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodDelete, "/api/v1/account", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	handlerTest.Router.ServeHTTP(w, req)
	return w
}

func Test_accountHandler_GetDeletionInfo(t *testing.T) {
	userId, err := uuid.NewV4()
	assert.Nil(t, err)

	ctx := newAccountTest(t, userId)
	defer ctx.teardown(t)

	project := addProject(t, ctx.handlerTest, "project", userId)
	addTimeEntries(t, ctx.handlerTest, 3, userId, project)
	addTeam(t, ctx.handlerTest, "team", userId)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/account/deletion-info", nil)
	ctx.handlerTest.Router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code, GetErrorMessageFromResponse(t, w.Body.Bytes()))

	var info struct {
		Enabled bool `json:"enabled"`
		Data    struct {
			Projects    int `json:"projects"`
			TimeEntries int `json:"timeEntries"`
			Teams       int `json:"teams"`
		} `json:"data"`
	}
	assert.Nil(t, json.Unmarshal(w.Body.Bytes(), &info))
	assert.True(t, info.Enabled)
	assert.Equal(t, 1, info.Data.Projects)
	assert.Equal(t, 3, info.Data.TimeEntries)
	assert.Equal(t, 1, info.Data.Teams)
}

func Test_accountHandler_DeleteAccountRequiresConfirmation(t *testing.T) {
	userId, err := uuid.NewV4()
	assert.Nil(t, err)

	ctx := newAccountTest(t, userId)
	defer ctx.teardown(t)

	project := addProject(t, ctx.handlerTest, "project", userId)

	for _, confirmation := range []string{"", "delete", "DELETE_ACCOUNT"} {
		w := deleteAccountRequest(ctx.handlerTest, confirmation)
		assert.Equal(t, http.StatusBadRequest, w.Code, "confirmation %q", confirmation)
		AssertErrorMessageEquals(t, w.Body.Bytes(), "confirmation_required")
	}

	// Nothing may be deleted without a valid confirmation.
	projects, err := ctx.handlerTest.ProjectUsecase.GetAllProjectsOfUser(userId)
	assert.Nil(t, err)
	assert.Len(t, projects, 1)
	assert.Equal(t, project.ID, projects[0].ID)
	assert.Empty(t, ctx.admin.deleted)
}

func Test_accountHandler_DeleteAccountRequiresFreshLogin(t *testing.T) {
	userId, err := uuid.NewV4()
	assert.Nil(t, err)

	ctx := newAccountTest(t, userId)
	defer ctx.teardown(t)

	ctx.token.ExpectedCalls = nil
	ctx.token.On("GetUserId").Return(userId, nil)
	ctx.token.On("GetAuthTime").Return(time.Now().Add(-10*time.Minute), nil)

	project := addProject(t, ctx.handlerTest, "project", userId)

	w := deleteAccountRequest(ctx.handlerTest, "DELETE")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	AssertErrorMessageEquals(t, w.Body.Bytes(), "reauth_required")

	projects, err := ctx.handlerTest.ProjectUsecase.GetAllProjectsOfUser(userId)
	assert.Nil(t, err)
	assert.Len(t, projects, 1)
	assert.Equal(t, project.ID, projects[0].ID)
	assert.Empty(t, ctx.admin.deleted)
}

func Test_accountHandler_DeleteAccount(t *testing.T) {
	userId, err := uuid.NewV4()
	assert.Nil(t, err)

	ctx := newAccountTest(t, userId)
	defer ctx.teardown(t)

	project := addProject(t, ctx.handlerTest, "project", userId)
	addTimeEntries(t, ctx.handlerTest, 2, userId, project)
	team := addTeam(t, ctx.handlerTest, "team", userId)

	w := deleteAccountRequest(ctx.handlerTest, "DELETE")
	assert.Equal(t, http.StatusOK, w.Code, GetErrorMessageFromResponse(t, w.Body.Bytes()))

	var result struct {
		Deleted bool `json:"deleted"`
	}
	assert.Nil(t, json.Unmarshal(w.Body.Bytes(), &result))
	assert.True(t, result.Deleted)

	projects, err := ctx.handlerTest.ProjectUsecase.GetAllProjectsOfUser(userId)
	assert.Nil(t, err)
	assert.Empty(t, projects)

	timeEntries, err := ctx.handlerTest.TimeEntryUsecase.GetAllTimeEntriesOfUser(userId)
	assert.Nil(t, err)
	assert.Empty(t, timeEntries)

	assignments, err := ctx.handlerTest.TeamUsecase.GetTeamsOfUser(userId)
	assert.Nil(t, err)
	assert.Empty(t, assignments)

	// The team had no other members, so it is removed as well.
	_, err = ctx.handlerTest.TeamUsecase.GetTeamById(team.ID)
	assert.Error(t, err)

	assert.Equal(t, []string{userId.String()}, ctx.admin.deleted)

	// The user's changelog entries must not survive the deletion.
	var changelogEntries int
	err = test.Database.DB.QueryRow(
		`SELECT COUNT(*) FROM change_log WHERE changed_by_user = $1`, userId).Scan(&changelogEntries)
	assert.Nil(t, err)
	assert.Equal(t, 0, changelogEntries)
}

func Test_accountHandler_DeleteAccountIsAvailableWithoutSubscription(t *testing.T) {
	userId, err := uuid.NewV4()
	assert.Nil(t, err)

	token := &authTokenMock{}
	token.On("GetUserId").Return(userId, nil)
	token.On("HasRole", model.RoleUser).Return(true, nil)
	token.On("HasRole", model.RoleAdmin).Return(false, nil)
	token.On("GetAuthTime").Return(time.Now(), nil)

	verifier := &tokenVerifierMock{}
	verifier.On("VerifyToken", mock.Anything).Return(token, nil)

	handlerTest := NewHandlerTest(verifier)
	handlerTest.subscriptionChecker = denyChecker{}
	teardown := handlerTest.SetupTest(t)
	defer teardown(t)

	addProject(t, handlerTest, "project", userId)

	// Every protected endpoint is blocked without a subscription ...
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	handlerTest.Router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusPaymentRequired, w.Code)

	// ... but the account endpoints stay reachable.
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/account/deletion-info", nil)
	handlerTest.Router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	w = deleteAccountRequest(handlerTest, "DELETE")
	assert.Equal(t, http.StatusOK, w.Code, GetErrorMessageFromResponse(t, w.Body.Bytes()))

	projects, err := handlerTest.ProjectUsecase.GetAllProjectsOfUser(userId)
	assert.Nil(t, err)
	assert.Empty(t, projects)
}

func Test_accountHandler_DeleteAccountUnavailableWhenAdminIsNotConfigured(t *testing.T) {
	userId, err := uuid.NewV4()
	assert.Nil(t, err)

	token := &authTokenMock{}
	token.On("GetUserId").Return(userId, nil)
	token.On("HasRole", model.RoleUser).Return(true, nil)
	token.On("HasRole", model.RoleAdmin).Return(false, nil)
	token.On("GetAuthTime").Return(time.Now(), nil)

	verifier := &tokenVerifierMock{}
	verifier.On("VerifyToken", mock.Anything).Return(token, nil)

	handlerTest := NewHandlerTest(verifier)
	handlerTest.accountAdmin = &fakeAccountAdmin{enabled: false}
	teardown := handlerTest.SetupTest(t)
	defer teardown(t)

	project := addProject(t, handlerTest, "project", userId)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/account/deletion-info", nil)
	handlerTest.Router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	var info struct {
		Enabled bool `json:"enabled"`
	}
	assert.Nil(t, json.Unmarshal(w.Body.Bytes(), &info))
	assert.False(t, info.Enabled)

	w = deleteAccountRequest(handlerTest, "DELETE")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	AssertErrorMessageEquals(t, w.Body.Bytes(), "account_deletion_unavailable")

	projects, err := handlerTest.ProjectUsecase.GetAllProjectsOfUser(userId)
	assert.Nil(t, err)
	assert.Len(t, projects, 1)
	assert.Equal(t, project.ID, projects[0].ID)
}

func Test_accountHandler_DeleteAccountTransfersSharedProject(t *testing.T) {
	userId, err := uuid.NewV4()
	assert.Nil(t, err)
	otherUserId, err := uuid.NewV4()
	assert.Nil(t, err)

	ctx := newAccountTest(t, userId)
	defer ctx.teardown(t)

	team := addTeam(t, ctx.handlerTest, "team", userId)
	project := addProject(t, ctx.handlerTest, "shared", userId)
	err = ctx.handlerTest.ProjectUsecase.AssignProjectToTeam(&project, &team, userId, "1")
	assert.Nil(t, err)

	_, err = ctx.handlerTest.TeamUsecase.AddUserToTeam(
		otherUserId, &team, model.RoleList{model.RoleUser}, userId, "1")
	assert.Nil(t, err)

	userEntry := addTimeEntries(t, ctx.handlerTest, 1, userId, project)[0]
	otherEntry := addTimeEntries(t, ctx.handlerTest, 1, otherUserId, project)[0]
	// The helper appends the entries before the repository assigns their IDs,
	// so reload them to get the persisted IDs.
	userEntries, err := ctx.handlerTest.TimeEntryUsecase.GetAllTimeEntriesOfUser(userId)
	assert.Nil(t, err)
	assert.Len(t, userEntries, 1)
	otherEntries, err := ctx.handlerTest.TimeEntryUsecase.GetAllTimeEntriesOfUser(otherUserId)
	assert.Nil(t, err)
	assert.Len(t, otherEntries, 1)
	userEntry.ID = userEntries[0].ID
	otherEntry.ID = otherEntries[0].ID

	w := deleteAccountRequest(ctx.handlerTest, "DELETE")
	assert.Equal(t, http.StatusOK, w.Code, GetErrorMessageFromResponse(t, w.Body.Bytes()))

	// The shared project is handed over to the remaining member instead of
	// being deleted with the account.
	projectFromDb, err := ctx.handlerTest.ProjectUsecase.GetProjectById(project.ID)
	assert.Nil(t, err)
	assert.Equal(t, otherUserId, projectFromDb.UserId)

	// The remaining member is promoted to admin.
	assert.True(t, ctx.handlerTest.TeamUsecase.IsUserAdminInTeam(otherUserId, team.ID))

	// The deleting user's time entries are gone, the other member's remain.
	_, err = ctx.handlerTest.TimeEntryUsecase.GetTimeEntryById(userEntry.ID)
	assert.Error(t, err)
	_, err = ctx.handlerTest.TimeEntryUsecase.GetTimeEntryById(otherEntry.ID)
	assert.Nil(t, err)

	_, err = ctx.handlerTest.TeamUsecase.GetTeamById(team.ID)
	assert.Nil(t, err)
}

func Test_accountHandler_DeleteAccountKeepsForeignProjectInMemberlessTeam(t *testing.T) {
	userId, err := uuid.NewV4()
	assert.Nil(t, err)
	otherUserId, err := uuid.NewV4()
	assert.Nil(t, err)

	ctx := newAccountTest(t, userId)
	defer ctx.teardown(t)

	team := addTeam(t, ctx.handlerTest, "team", userId)
	ownProject := addProject(t, ctx.handlerTest, "own", userId)
	err = ctx.handlerTest.ProjectUsecase.AssignProjectToTeam(&ownProject, &team, userId, "1")
	assert.Nil(t, err)

	foreignProject := addProject(t, ctx.handlerTest, "foreign", otherUserId)
	err = ctx.handlerTest.ProjectUsecase.AssignProjectToTeam(&foreignProject, &team, userId, "1")
	assert.Nil(t, err)

	w := deleteAccountRequest(ctx.handlerTest, "DELETE")
	assert.Equal(t, http.StatusOK, w.Code, GetErrorMessageFromResponse(t, w.Body.Bytes()))

	// The team still holds another user's project, so it must not be deleted.
	_, err = ctx.handlerTest.TeamUsecase.GetTeamById(team.ID)
	assert.Nil(t, err)

	_, err = ctx.handlerTest.ProjectUsecase.GetProjectById(ownProject.ID)
	assert.Error(t, err)

	foreignFromDb, err := ctx.handlerTest.ProjectUsecase.GetProjectById(foreignProject.ID)
	assert.Nil(t, err)
	assert.Equal(t, otherUserId, foreignFromDb.UserId)
}

// Keep the subscription import used even if the deny checker is removed later.
var _ subscription.Checker = denyChecker{}
