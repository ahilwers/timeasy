package postgresql

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/gofrs/uuid"
	"github.com/lib/pq"

	"timeasy-server/pkg/domain/model"
	"timeasy-server/pkg/domain/repository"
)

// accountDeletionClientID marks changelog entries that were created by the
// account deletion itself. Clients must not filter these out as their own
// changes.
const accountDeletionClientID = "account-deletion"

type postgresqlAccountRepository struct {
	db *sql.DB
}

func NewPostgreSQLAccountRepository(db *sql.DB) repository.AccountRepository {
	return &postgresqlAccountRepository{db: db}
}

func (repo *postgresqlAccountRepository) GetDeletionSummary(userID uuid.UUID) (*model.AccountDeletionSummary, error) {
	summary := &model.AccountDeletionSummary{}
	err := repo.db.QueryRow(`
		SELECT
			(SELECT COUNT(*) FROM projects WHERE user_id = $1 AND deleted = false),
			(SELECT COUNT(*) FROM time_entries WHERE user_id = $1 AND deleted = false),
			(SELECT COUNT(*) FROM user_team_assignments WHERE user_id = $1::text)
	`, userID).Scan(&summary.Projects, &summary.TimeEntries, &summary.Teams)
	if err != nil {
		return nil, fmt.Errorf("failed to read account deletion summary: %w", err)
	}
	return summary, nil
}

func (repo *postgresqlAccountRepository) DeleteUserData(userID uuid.UUID) error {
	tx, err := repo.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin account deletion transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	ownedProjects, err := loadOwnedProjects(tx, userID)
	if err != nil {
		return err
	}
	assignments, err := loadTeamAssignments(tx, userID)
	if err != nil {
		return err
	}

	projectsToDelete := make(map[uuid.UUID]struct{})
	projectTransfers := make(map[uuid.UUID]uuid.UUID)
	teamUpdates := make(map[uuid.UUID]uuid.UUID)
	assignmentPromotions := make(map[uuid.UUID]teamMember)
	deletedTeams := make(map[uuid.UUID]struct{})
	processedTeams := make(map[uuid.UUID]struct{})

	// Projects that are not shared with a live team are private and are
	// removed together with their time entries.
	for _, project := range ownedProjects {
		if !project.TeamID.Valid || project.TeamDeleted {
			projectsToDelete[project.ID] = struct{}{}
		}
	}

	for _, assignment := range assignments {
		if _, processed := processedTeams[assignment.TeamID]; processed {
			continue
		}
		processedTeams[assignment.TeamID] = struct{}{}

		members, err := loadTeamMembers(tx, assignment.TeamID, userID)
		if err != nil {
			return err
		}
		if len(members) == 0 {
			if err := markTeamForDeletion(tx, assignment.TeamID, userID, deletedTeams, projectsToDelete); err != nil {
				return err
			}
			continue
		}

		newAdmin, promote := chooseAdmin(members)
		if promote {
			newAdmin.Roles = promotedRoles(newAdmin.Roles)
			assignmentPromotions[newAdmin.AssignmentID] = newAdmin
			teamUpdates[assignment.TeamID] = newAdmin.UserID
		}
		for _, project := range ownedProjects {
			if projectDeletedOrNotInTeam(project, assignment.TeamID) {
				continue
			}
			if _, deleted := projectsToDelete[project.ID]; deleted {
				continue
			}
			projectTransfers[project.ID] = newAdmin.UserID
		}
	}

	// A user can own a project in a team they are no longer a member of.
	// Transfer it to the team's admin instead of leaving a dangling owner.
	for _, project := range ownedProjects {
		if !project.TeamID.Valid || project.TeamDeleted {
			continue
		}
		if _, processed := processedTeams[project.TeamID.UUID]; processed {
			continue
		}
		processedTeams[project.TeamID.UUID] = struct{}{}

		members, err := loadTeamMembers(tx, project.TeamID.UUID, userID)
		if err != nil {
			return err
		}
		if len(members) == 0 {
			if err := markTeamForDeletion(tx, project.TeamID.UUID, userID, deletedTeams, projectsToDelete); err != nil {
				return err
			}
			continue
		}
		newAdmin, promote := chooseAdmin(members)
		if promote {
			newAdmin.Roles = promotedRoles(newAdmin.Roles)
			assignmentPromotions[newAdmin.AssignmentID] = newAdmin
			teamUpdates[project.TeamID.UUID] = newAdmin.UserID
		}
		projectTransfers[project.ID] = newAdmin.UserID
	}

	projectIDs := keyList(projectsToDelete)
	timeEntryIDs, err := loadTimeEntryIDs(tx, userID, projectIDs)
	if err != nil {
		return err
	}
	assignmentIDs := make([]uuid.UUID, 0, len(assignments))
	for _, assignment := range assignments {
		assignmentIDs = append(assignmentIDs, assignment.ID)
	}
	teamIDs := keyList(deletedTeams)

	// Delete in foreign-key order: connections/issues reference projects,
	// time entries reference issues, and projects/assignments reference teams.
	if err := deleteExternalConnections(tx, userID, projectIDs); err != nil {
		return err
	}
	if err := execTx(tx,
		`DELETE FROM time_entries WHERE user_id = $1 OR project_id = ANY($2::uuid[])`,
		userID, pq.Array(uuidStrings(projectIDs))); err != nil {
		return err
	}
	if err := execTx(tx,
		`DELETE FROM external_issues WHERE project_id = ANY($1::uuid[])`,
		pq.Array(uuidStrings(projectIDs))); err != nil {
		return err
	}
	if err := execTx(tx,
		`DELETE FROM user_external_accounts WHERE user_id = $1`, userID); err != nil {
		return err
	}
	if err := execTx(tx,
		`DELETE FROM projects WHERE id = ANY($1::uuid[])`,
		pq.Array(uuidStrings(projectIDs))); err != nil {
		return err
	}
	if err := execTx(tx,
		`DELETE FROM user_team_assignments WHERE user_id = $1`, userID.String()); err != nil {
		return err
	}
	if len(teamIDs) > 0 {
		if err := execTx(tx,
			`DELETE FROM user_team_assignments WHERE team_id = ANY($1::uuid[])`,
			pq.Array(uuidStrings(teamIDs))); err != nil {
			return err
		}
		if err := execTx(tx,
			`DELETE FROM teams WHERE id = ANY($1::uuid[])`,
			pq.Array(uuidStrings(teamIDs))); err != nil {
			return err
		}
	}

	for projectID, newOwner := range projectTransfers {
		if err := execTx(tx,
			`UPDATE projects SET user_id = $1 WHERE id = $2`, newOwner, projectID); err != nil {
			return err
		}
	}
	for assignmentID, member := range assignmentPromotions {
		if err := execTx(tx,
			`UPDATE user_team_assignments SET roles = $1 WHERE id = $2`,
			strings.Join(member.Roles, ","), assignmentID); err != nil {
			return err
		}
	}

	// Remove the user's audit trail and all changelog entries that point at
	// hard-deleted entities. Without this, other clients would receive
	// "phantom" deletions for rows that no longer exist.
	deletedEntityIDs := append([]uuid.UUID{}, projectIDs...)
	deletedEntityIDs = append(deletedEntityIDs, timeEntryIDs...)
	deletedEntityIDs = append(deletedEntityIDs, teamIDs...)
	deletedEntityIDs = append(deletedEntityIDs, assignmentIDs...)
	if err := execTx(tx,
		`DELETE FROM change_log WHERE changed_by_user = $1 OR entity_id = ANY($2::uuid[])`,
		userID, pq.Array(uuidStrings(deletedEntityIDs))); err != nil {
		return err
	}

	// Tell remaining team members that the shared project or team changed.
	for teamID, adminID := range teamUpdates {
		if err := insertChangelogEntry(tx, model.EntityTypeTeam, teamID, model.OperationUpdated, adminID); err != nil {
			return err
		}
	}
	for projectID, newOwner := range projectTransfers {
		if err := insertChangelogEntry(tx, model.EntityTypeProject, projectID, model.OperationUpdated, newOwner); err != nil {
			return err
		}
	}
	for assignmentID, member := range assignmentPromotions {
		if err := insertChangelogEntry(tx, model.EntityTypeUserTeamAssignment, assignmentID, model.OperationUpdated, member.UserID); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit account deletion: %w", err)
	}
	return nil
}

type accountProject struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	TeamID      uuid.NullUUID
	TeamDeleted bool
}

type accountAssignment struct {
	ID     uuid.UUID
	TeamID uuid.UUID
}

type teamMember struct {
	AssignmentID uuid.UUID
	UserID       uuid.UUID
	Roles        []string
}

func loadOwnedProjects(tx *sql.Tx, userID uuid.UUID) ([]accountProject, error) {
	rows, err := tx.Query(`
		SELECT p.id, p.team_id, COALESCE(t.deleted, false)
		FROM projects p
		LEFT JOIN teams t ON p.team_id = t.id
		WHERE p.user_id = $1
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to load owned projects: %w", err)
	}
	defer rows.Close()

	var projects []accountProject
	for rows.Next() {
		var project accountProject
		if err := rows.Scan(&project.ID, &project.TeamID, &project.TeamDeleted); err != nil {
			return nil, fmt.Errorf("failed to scan owned project: %w", err)
		}
		projects = append(projects, project)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read owned projects: %w", err)
	}
	return projects, nil
}

func loadTeamAssignments(tx *sql.Tx, userID uuid.UUID) ([]accountAssignment, error) {
	rows, err := tx.Query(`
		SELECT a.id, a.team_id
		FROM user_team_assignments a
		JOIN teams t ON a.team_id = t.id
		WHERE a.user_id = $1 AND t.deleted = false
	`, userID.String())
	if err != nil {
		return nil, fmt.Errorf("failed to load team assignments: %w", err)
	}
	defer rows.Close()

	var assignments []accountAssignment
	for rows.Next() {
		var assignment accountAssignment
		if err := rows.Scan(&assignment.ID, &assignment.TeamID); err != nil {
			return nil, fmt.Errorf("failed to scan team assignment: %w", err)
		}
		assignments = append(assignments, assignment)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read team assignments: %w", err)
	}
	return assignments, nil
}

func loadTeamMembers(tx *sql.Tx, teamID uuid.UUID, excludedUserID uuid.UUID) ([]teamMember, error) {
	rows, err := tx.Query(`
		SELECT a.id, a.user_id, a.roles
		FROM user_team_assignments a
		JOIN teams t ON a.team_id = t.id
		WHERE a.team_id = $1 AND a.user_id <> $2 AND t.deleted = false
		ORDER BY a.id
	`, teamID, excludedUserID.String())
	if err != nil {
		return nil, fmt.Errorf("failed to load team members: %w", err)
	}
	defer rows.Close()

	var members []teamMember
	for rows.Next() {
		var member teamMember
		var userID string
		var roles string
		if err := rows.Scan(&member.AssignmentID, &userID, &roles); err != nil {
			return nil, fmt.Errorf("failed to scan team member: %w", err)
		}
		parsedUserID, err := uuid.FromString(userID)
		if err != nil {
			return nil, fmt.Errorf("invalid user id %q in team assignment: %w", userID, err)
		}
		member.UserID = parsedUserID
		member.Roles = splitRoles(roles)
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read team members: %w", err)
	}
	return members, nil
}

func loadTeamProjects(tx *sql.Tx, teamID uuid.UUID) ([]accountProject, error) {
	rows, err := tx.Query(`SELECT id, user_id FROM projects WHERE team_id = $1`, teamID)
	if err != nil {
		return nil, fmt.Errorf("failed to load team projects: %w", err)
	}
	defer rows.Close()

	var projects []accountProject
	for rows.Next() {
		var project accountProject
		if err := rows.Scan(&project.ID, &project.UserID); err != nil {
			return nil, fmt.Errorf("failed to scan team project: %w", err)
		}
		projects = append(projects, project)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read team projects: %w", err)
	}
	return projects, nil
}

func loadTimeEntryIDs(tx *sql.Tx, userID uuid.UUID, projectIDs []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(`
		SELECT id FROM time_entries
		WHERE user_id = $1 OR project_id = ANY($2::uuid[])
	`, userID, pq.Array(uuidStrings(projectIDs)))
	if err != nil {
		return nil, fmt.Errorf("failed to load time entry ids: %w", err)
	}
	defer rows.Close()

	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan time entry id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read time entry ids: %w", err)
	}
	return ids, nil
}

func deleteExternalConnections(tx *sql.Tx, userID uuid.UUID, projectIDs []uuid.UUID) error {
	return execTx(tx, `
		DELETE FROM external_connections
		WHERE project_id = ANY($1::uuid[])
		   OR user_account_id IN (SELECT id FROM user_external_accounts WHERE user_id = $2)
	`, pq.Array(uuidStrings(projectIDs)), userID)
}

func markTeamForDeletion(tx *sql.Tx, teamID uuid.UUID, deletingUserID uuid.UUID, deletedTeams map[uuid.UUID]struct{}, projectsToDelete map[uuid.UUID]struct{}) error {
	projects, err := loadTeamProjects(tx, teamID)
	if err != nil {
		return err
	}
	// Never delete another user's project just because the team lost its last
	// member. Keep the team and remove only the deleting user's projects then.
	hasForeignProjects := false
	for _, project := range projects {
		if project.UserID != deletingUserID {
			hasForeignProjects = true
			break
		}
	}
	if hasForeignProjects {
		for _, project := range projects {
			if project.UserID == deletingUserID {
				projectsToDelete[project.ID] = struct{}{}
			}
		}
		return nil
	}
	if _, alreadyDeleted := deletedTeams[teamID]; alreadyDeleted {
		return nil
	}
	deletedTeams[teamID] = struct{}{}
	for _, project := range projects {
		projectsToDelete[project.ID] = struct{}{}
	}
	return nil
}

func chooseAdmin(members []teamMember) (teamMember, bool) {
	for _, member := range members {
		if hasAdminRole(member.Roles) {
			return member, false
		}
	}
	return members[0], true
}

func projectDeletedOrNotInTeam(project accountProject, teamID uuid.UUID) bool {
	return !project.TeamID.Valid || project.TeamDeleted || project.TeamID.UUID != teamID
}

func hasAdminRole(roles []string) bool {
	for _, role := range roles {
		if strings.EqualFold(strings.TrimSpace(role), model.RoleAdmin) {
			return true
		}
	}
	return false
}

func promotedRoles(roles []string) []string {
	result := make([]string, 0, len(roles)+2)
	for _, role := range roles {
		if trimmed := strings.TrimSpace(role); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	if len(result) == 0 {
		result = append(result, model.RoleUser)
	}
	if !hasAdminRole(result) {
		result = append(result, model.RoleAdmin)
	}
	return result
}

func splitRoles(roles string) []string {
	if strings.TrimSpace(roles) == "" {
		return nil
	}
	return strings.Split(roles, ",")
}

func keyList[T any](values map[uuid.UUID]T) []uuid.UUID {
	keys := make([]uuid.UUID, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}

func uuidStrings(ids []uuid.UUID) []string {
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		values = append(values, id.String())
	}
	return values
}

func execTx(tx *sql.Tx, query string, args ...any) error {
	if _, err := tx.Exec(query, args...); err != nil {
		return fmt.Errorf("account deletion query failed: %w", err)
	}
	return nil
}

func insertChangelogEntry(tx *sql.Tx, entityType model.EntityType, entityID uuid.UUID, operation model.Operation, userID uuid.UUID) error {
	if _, err := tx.Exec(`
		INSERT INTO change_log (entity_type, entity_id, operation, changed_by_user, changed_by_client, changed_at)
		VALUES ($1, $2, $3, $4, $5, now())
	`, string(entityType), entityID, string(operation), userID, accountDeletionClientID); err != nil {
		return fmt.Errorf("failed to write account deletion changelog entry: %w", err)
	}
	return nil
}
