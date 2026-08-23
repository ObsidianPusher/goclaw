package sqlitestore

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func TestSQLiteActivityStoreListEmptyAndStoredEntries(t *testing.T) {
	db, err := OpenDB(filepath.Join(t.TempDir(), "activity.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	activity := NewSQLiteActivityStore(db)
	ctx := store.WithTenantID(context.Background(), store.MasterTenantID)

	logs, err := activity.List(ctx, store.ActivityListOpts{Limit: 20})
	if err != nil {
		t.Fatalf("List empty activity log: %v", err)
	}
	if len(logs) != 0 {
		t.Fatalf("List empty activity log = %d entries, want 0", len(logs))
	}

	if err := activity.Log(ctx, &store.ActivityLog{
		ActorType:  "user",
		ActorID:    "system",
		Action:     "agent.created",
		EntityType: "agent",
		EntityID:   "agent-1",
		Details:    []byte(`{"source":"test"}`),
	}); err != nil {
		t.Fatalf("Log activity: %v", err)
	}
	if err := activity.Log(ctx, &store.ActivityLog{
		ActorType: "user",
		ActorID:   "system",
		Action:    "agent.updated",
	}); err != nil {
		t.Fatalf("Log activity without details: %v", err)
	}

	logs, err = activity.List(ctx, store.ActivityListOpts{Limit: 20})
	if err != nil {
		t.Fatalf("List stored activity log: %v", err)
	}
	if len(logs) != 2 {
		t.Fatalf("List stored activity log = %#v, want two entries", logs)
	}
	entries := make(map[string]store.ActivityLog, len(logs))
	for _, log := range logs {
		entries[log.Action] = log
	}
	if entries["agent.created"].CreatedAt.IsZero() || entries["agent.updated"].CreatedAt.IsZero() {
		t.Fatalf("stored activity entries have invalid timestamps: %#v", logs)
	}
	if string(entries["agent.updated"].Details) != "null" {
		t.Fatalf("activity log without details = %q, want JSON null", entries["agent.updated"].Details)
	}
}
