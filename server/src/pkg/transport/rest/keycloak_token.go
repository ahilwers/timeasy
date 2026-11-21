package rest

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofrs/uuid"
	"github.com/lestrrat-go/jwx/v4/jwt"
)

type keycloakToken struct {
	token jwt.Token
}

func NewKeycloakToken(token jwt.Token) AuthToken {
	return &keycloakToken{
		token: token,
	}
}

func (v *keycloakToken) GetUserId() (uuid.UUID, error) {
	idStr, ok := v.token.Subject()
	if !ok || idStr == "" {
		return uuid.Nil, fmt.Errorf("token does not contain a subject")
	}
	return uuid.FromString(idStr)
}

// GetAuthTime returns the time of the original authentication. Keycloak keeps
// it stable across refresh-token grants, so it can be used to require a fresh
// login for destructive operations.
func (v *keycloakToken) GetAuthTime() (time.Time, error) {
	raw, ok := v.token.Field("auth_time")
	if !ok {
		return time.Time{}, fmt.Errorf("token does not contain auth_time")
	}
	switch value := raw.(type) {
	case float64:
		return time.Unix(int64(value), 0), nil
	case int64:
		return time.Unix(value, 0), nil
	case json.Number:
		seconds, err := value.Int64()
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid auth_time: %w", err)
		}
		return time.Unix(seconds, 0), nil
	case string:
		seconds, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid auth_time: %w", err)
		}
		return time.Unix(seconds, 0), nil
	default:
		return time.Time{}, fmt.Errorf("auth_time has unexpected type %T", raw)
	}
}

func (v *keycloakToken) HasRole(role string) (bool, error) {
	roles, err := v.GetRoles()
	if err != nil {
		return false, err
	}
	for _, r := range roles {
		if strings.EqualFold(r, role) {
			return true, nil
		}
	}
	return false, nil
}

func (v *keycloakToken) GetRoles() ([]string, error) {
	roles := []string{}
	realmAccess, ok := v.token.Field("realm_access")
	if !ok {
		return roles, fmt.Errorf("private claims do not contain realm_access")
	}
	realmAccessMap, ok := realmAccess.(map[string]interface{})
	if !ok {
		return roles, fmt.Errorf("realm_access is not an object")
	}
	roleIntf, ok := realmAccessMap["roles"]
	if !ok {
		return roles, fmt.Errorf("realm_access does not contain roles")
	}
	roleArray, ok := roleIntf.([]interface{})
	if !ok {
		return roles, fmt.Errorf("realm_access roles is not an array")
	}
	for _, roleIntf := range roleArray {
		role, ok := roleIntf.(string)
		if !ok {
			return roles, fmt.Errorf("realm_access contains a non-string role")
		}
		roles = append(roles, role)
	}
	return roles, nil
}
