package sqlitestore

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func TestSQLiteUserStore_ListUsersExcludesSoftDeletedUsers(t *testing.T) {
	db, err := OpenDB(filepath.Join(t.TempDir(), "users.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	users := NewSQLiteUserStore(db)
	user := &store.UserData{ID: store.GenNewID(), UserID: "soft-deleted-user", Status: "active"}
	if err := users.CreateUser(context.Background(), user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if err := users.DeleteUser(context.Background(), user.ID, false); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}

	listed, err := users.ListUsers(context.Background(), "", 50, 0)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(listed) != 0 {
		t.Fatalf("ListUsers() = %#v, want no soft-deleted users", listed)
	}
}
