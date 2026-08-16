# Archived PostgreSQL Migrations

PostgreSQL support was removed in commit 24c53301 (2026-07-18).
These migration files are preserved for historical reference only.

The project now uses SQLite exclusively with migrations managed in:
- `internal/store/sqlitestore/schema.sql` (full schema)
- `internal/store/sqlitestore/schema.go` (incremental migrations)

Current SQLite schema version: 33

