package sessionops

import (
	"context"
	"slices"

	"github.com/nextlevelbuilder/goclaw/internal/permissions"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func CanSeeAll(role permissions.Role, ownerIDs []string, userID string) bool {
	if permissions.HasMinRole(role, permissions.RoleAdmin) {
		return true
	}
	if userID != "" && slices.Contains(ownerIDs, userID) {
		return true
	}
	return false
}

func CanAccessSession(ctx context.Context, sessions store.SessionStore, role permissions.Role, ownerIDs []string, userID, key string) (bool, bool) {
	if CanSeeAll(role, ownerIDs, userID) {
		return true, true
	}
	sess := sessions.Get(ctx, key)
	if sess == nil {
		return false, false
	}
	return sess.UserID == userID, true
}
