package sqlitestore

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

func TestSQLiteAgentStore_Delete_PreservesAttachmentsByNullingCreator(t *testing.T) {
	db := newAgentDeleteTestDB(t)
	tenantID, doomedAgentID := seedAttachmentCreatorFixture(t, db)
	store := NewSQLiteAgentStore(db)

	if err := store.Delete(sqliteTenantCtx(tenantID), doomedAgentID); err != nil {
		t.Fatalf("Delete() with created attachment metadata failed: %v", err)
	}

	assertAttachmentCreatorCleared(t, db, doomedAgentID)
}

func TestEnsureSchema_V32Migration_RepairsAttachmentCreatorForeignKey(t *testing.T) {
	db := openTestDBAtVersion(t, 32)
	tenantID, doomedAgentID := seedAttachmentCreatorFixture(t, db)

	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema(v32→current) failed: %v", err)
	}

	store := NewSQLiteAgentStore(db)
	if err := store.Delete(sqliteTenantCtx(tenantID), doomedAgentID); err != nil {
		t.Fatalf("Delete() after migration failed: %v", err)
	}

	assertAttachmentCreatorCleared(t, db, doomedAgentID)
}

func TestSQLiteAgentStore_Delete_ClearsLegacyNullableAgentReferencesBeforeDelete(t *testing.T) {
	db, tenantID, doomedAgentID := newLegacyAgentDeleteCompatDB(t)
	store := NewSQLiteAgentStore(db)

	if err := store.Delete(sqliteTenantCtx(tenantID), doomedAgentID); err != nil {
		t.Fatalf("Delete() on legacy nullable references failed: %v", err)
	}

	assertLegacyNullableReferencesCleared(t, db, doomedAgentID)
}

func newAgentDeleteTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := OpenDB(filepath.Join(t.TempDir(), "agent_delete_test.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	if err := EnsureSchema(db); err != nil {
		db.Close()
		t.Fatalf("EnsureSchema: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func seedAttachmentCreatorFixture(t *testing.T, db *sql.DB) (tenantID, doomedAgentID uuid.UUID) {
	t.Helper()

	tenantID = uuid.Must(uuid.NewV7())
	keeperAgentID := uuid.Must(uuid.NewV7())
	doomedAgentID = uuid.Must(uuid.NewV7())
	teamID := uuid.Must(uuid.NewV7())
	taskID := uuid.Must(uuid.NewV7())
	attachmentID := uuid.Must(uuid.NewV7())

	if _, err := db.Exec(
		`INSERT INTO tenants (id, name, slug, status) VALUES (?,?,?,'active')`,
		tenantID.String(), "agent-del-"+tenantID.String()[:8], "ad"+tenantID.String()[:8],
	); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}

	for _, agent := range []struct {
		id  uuid.UUID
		key string
	}{
		{keeperAgentID, "keeper-" + keeperAgentID.String()[:8]},
		{doomedAgentID, "doomed-" + doomedAgentID.String()[:8]},
	} {
		if _, err := db.Exec(
			`INSERT INTO agents (id, tenant_id, agent_key, agent_type, status, provider, model, owner_id)
			 VALUES (?,?,?,'predefined','active','test','test-model','owner')`,
			agent.id.String(), tenantID.String(), agent.key,
		); err != nil {
			t.Fatalf("seed agent %s: %v", agent.key, err)
		}
	}

	if _, err := db.Exec(
		`INSERT INTO agent_teams (id, name, lead_agent_id, created_by, tenant_id)
		 VALUES (?,?,?,?,?)`,
		teamID.String(), "Delete Test Team", keeperAgentID.String(), "owner", tenantID.String(),
	); err != nil {
		t.Fatalf("seed team: %v", err)
	}

	if _, err := db.Exec(
		`INSERT INTO team_tasks (id, team_id, subject, tenant_id)
		 VALUES (?,?,?,?)`,
		taskID.String(), teamID.String(), "delete-agent regression", tenantID.String(),
	); err != nil {
		t.Fatalf("seed team task: %v", err)
	}

	if _, err := db.Exec(
		`INSERT INTO team_task_attachments (
			id, task_id, team_id, chat_id, path, base_name, file_size, mime_type,
			created_by_agent_id, created_by_sender_id, metadata, tenant_id
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		attachmentID.String(), taskID.String(), teamID.String(), "",
		"/tmp/evidence.txt", "evidence.txt", 128, "text/plain",
		doomedAgentID.String(), "user-1", "{}", tenantID.String(),
	); err != nil {
		t.Fatalf("seed attachment: %v", err)
	}

	personalDocID := uuid.Must(uuid.NewV7())
	if _, err := db.Exec(
		`INSERT INTO vault_documents (
			id, tenant_id, agent_id, team_id, chat_id, scope, custom_scope, path,
			path_basename, title, doc_type, content_hash, summary, metadata
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		personalDocID.String(), tenantID.String(), doomedAgentID.String(), nil, nil,
		"personal", nil, "/vault/personal/note.md", "note.md", "note", "note", "hash-personal", "", "{}",
	); err != nil {
		t.Fatalf("seed personal vault doc: %v", err)
	}

	customDocID := uuid.Must(uuid.NewV7())
	if _, err := db.Exec(
		`INSERT INTO vault_documents (
			id, tenant_id, agent_id, team_id, chat_id, scope, custom_scope, path,
			path_basename, title, doc_type, content_hash, summary, metadata
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		customDocID.String(), tenantID.String(), doomedAgentID.String(), nil, nil,
		"custom", "legacy-orphan-safe", "/vault/custom/doc.md", "doc.md", "doc", "note", "hash-custom", "", "{}",
	); err != nil {
		t.Fatalf("seed custom vault doc: %v", err)
	}

	return tenantID, doomedAgentID
}

func assertAttachmentCreatorCleared(t *testing.T, db *sql.DB, deletedAgentID uuid.UUID) {
	t.Helper()

	var (
		remainingAgentCount int
		attachmentCount     int
		creatorID           sql.NullString
	)
	if err := db.QueryRow(`SELECT COUNT(*) FROM agents WHERE id = ?`, deletedAgentID.String()).Scan(&remainingAgentCount); err != nil {
		t.Fatalf("count deleted agent: %v", err)
	}
	if remainingAgentCount != 0 {
		t.Fatalf("deleted agent still exists: count=%d", remainingAgentCount)
	}

	if err := db.QueryRow(`SELECT COUNT(*), created_by_agent_id FROM team_task_attachments GROUP BY created_by_agent_id`).Scan(&attachmentCount, &creatorID); err != nil {
		t.Fatalf("read attachment creator: %v", err)
	}
	if attachmentCount != 1 {
		t.Fatalf("attachment count = %d, want 1", attachmentCount)
	}
	if creatorID.Valid {
		t.Fatalf("attachment creator not cleared, got %q", creatorID.String)
	}

	var personalCount int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM vault_documents WHERE agent_id = ? AND scope = 'personal'`,
		deletedAgentID.String(),
	).Scan(&personalCount); err != nil {
		t.Fatalf("count personal vault docs: %v", err)
	}
	if personalCount != 0 {
		t.Fatalf("personal vault docs should be deleted, found %d", personalCount)
	}

	var customDetachedCount int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM vault_documents WHERE agent_id IS NULL AND scope = 'custom'`,
	).Scan(&customDetachedCount); err != nil {
		t.Fatalf("count detached custom vault docs: %v", err)
	}
	if customDetachedCount != 1 {
		t.Fatalf("detached custom vault docs = %d, want 1", customDetachedCount)
	}
}

func newLegacyAgentDeleteCompatDB(t *testing.T) (*sql.DB, uuid.UUID, uuid.UUID) {
	t.Helper()

	db, err := OpenDB(filepath.Join(t.TempDir(), "agent_delete_legacy_compat.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	stmts := []string{
		`CREATE TABLE agents (
			id TEXT NOT NULL PRIMARY KEY,
			tenant_id TEXT NOT NULL,
			agent_key TEXT NOT NULL
		)`,
		`CREATE TABLE cron_run_logs (
			id TEXT NOT NULL PRIMARY KEY,
			agent_id TEXT REFERENCES agents(id)
		)`,
		`CREATE TABLE team_tasks (
			id TEXT NOT NULL PRIMARY KEY,
			owner_agent_id TEXT REFERENCES agents(id),
			created_by_agent_id TEXT REFERENCES agents(id)
		)`,
		`CREATE TABLE team_task_comments (
			id TEXT NOT NULL PRIMARY KEY,
			task_id TEXT NOT NULL REFERENCES team_tasks(id),
			agent_id TEXT REFERENCES agents(id)
		)`,
		`CREATE TABLE team_task_attachments (
			id TEXT NOT NULL PRIMARY KEY,
			task_id TEXT NOT NULL REFERENCES team_tasks(id),
			created_by_agent_id TEXT REFERENCES agents(id)
		)`,
		`CREATE TABLE vault_documents (
			id TEXT NOT NULL PRIMARY KEY,
			agent_id TEXT REFERENCES agents(id)
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("create legacy schema: %v", err)
		}
	}

	tenantID := uuid.Must(uuid.NewV7())
	doomedAgentID := uuid.Must(uuid.NewV7())
	keeperAgentID := uuid.Must(uuid.NewV7())
	taskID := uuid.Must(uuid.NewV7())

	for _, agent := range []struct {
		id  uuid.UUID
		key string
	}{
		{keeperAgentID, "keeper-" + keeperAgentID.String()[:8]},
		{doomedAgentID, "doomed-" + doomedAgentID.String()[:8]},
	} {
		if _, err := db.Exec(
			`INSERT INTO agents (id, tenant_id, agent_key) VALUES (?,?,?)`,
			agent.id.String(), tenantID.String(), agent.key,
		); err != nil {
			t.Fatalf("insert legacy agent %s: %v", agent.key, err)
		}
	}

	if _, err := db.Exec(`INSERT INTO cron_run_logs (id, agent_id) VALUES (?, ?)`, uuid.Must(uuid.NewV7()).String(), doomedAgentID.String()); err != nil {
		t.Fatalf("insert cron_run_logs: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO team_tasks (id, owner_agent_id, created_by_agent_id) VALUES (?, ?, ?)`,
		taskID.String(), doomedAgentID.String(), doomedAgentID.String(),
	); err != nil {
		t.Fatalf("insert team_tasks: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO team_task_comments (id, task_id, agent_id) VALUES (?, ?, ?)`,
		uuid.Must(uuid.NewV7()).String(), taskID.String(), doomedAgentID.String(),
	); err != nil {
		t.Fatalf("insert team_task_comments: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO team_task_attachments (id, task_id, created_by_agent_id) VALUES (?, ?, ?)`,
		uuid.Must(uuid.NewV7()).String(), taskID.String(), doomedAgentID.String(),
	); err != nil {
		t.Fatalf("insert team_task_attachments: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO vault_documents (id, agent_id) VALUES (?, ?)`,
		uuid.Must(uuid.NewV7()).String(), doomedAgentID.String(),
	); err != nil {
		t.Fatalf("insert vault_documents: %v", err)
	}

	return db, tenantID, doomedAgentID
}

func assertLegacyNullableReferencesCleared(t *testing.T, db *sql.DB, deletedAgentID uuid.UUID) {
	t.Helper()

	var remainingAgentCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM agents WHERE id = ?`, deletedAgentID.String()).Scan(&remainingAgentCount); err != nil {
		t.Fatalf("count legacy deleted agent: %v", err)
	}
	if remainingAgentCount != 0 {
		t.Fatalf("deleted legacy agent still exists: count=%d", remainingAgentCount)
	}

	checks := []struct {
		name  string
		query string
	}{
		{"cron_run_logs.agent_id", `SELECT COUNT(*) FROM cron_run_logs WHERE agent_id IS NOT NULL`},
		{"team_tasks.owner_agent_id", `SELECT COUNT(*) FROM team_tasks WHERE owner_agent_id IS NOT NULL`},
		{"team_tasks.created_by_agent_id", `SELECT COUNT(*) FROM team_tasks WHERE created_by_agent_id IS NOT NULL`},
		{"team_task_comments.agent_id", `SELECT COUNT(*) FROM team_task_comments WHERE agent_id IS NOT NULL`},
		{"team_task_attachments.created_by_agent_id", `SELECT COUNT(*) FROM team_task_attachments WHERE created_by_agent_id IS NOT NULL`},
		{"vault_documents.agent_id", `SELECT COUNT(*) FROM vault_documents WHERE agent_id IS NOT NULL`},
	}
	for _, check := range checks {
		var remaining int
		if err := db.QueryRow(check.query).Scan(&remaining); err != nil {
			t.Fatalf("query %s: %v", check.name, err)
		}
		if remaining != 0 {
			t.Fatalf("%s still has %d non-null references", check.name, remaining)
		}
	}
}
