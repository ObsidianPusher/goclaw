package sessionops

import (
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/permissions"
)

func TestCanSeeAll_IsOwnerOnly(t *testing.T) {
	t.Parallel()

	if CanSeeAll(permissions.RoleAdmin, []string{"system"}, "alice") {
		t.Fatal("tenant admin should not automatically see other users' sessions")
	}
	if !CanSeeAll(permissions.RoleOwner, nil, "alice") {
		t.Fatal("owner role should see all sessions")
	}
	if !CanSeeAll(permissions.RoleViewer, []string{"system"}, "system") {
		t.Fatal("configured owner ID should see all sessions")
	}
}
