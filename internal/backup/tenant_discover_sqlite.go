package backup

import (
	"context"
	"database/sql"
)

// DiscoverTenantTables is a no-op in the SQLite-only edition.
// The tenant backup registry remains for compatibility, but there is no
// schema discovery path to validate against a PostgreSQL catalog anymore.
func DiscoverTenantTables(_ context.Context, _ *sql.DB) (map[string]bool, error) {
	return nil, nil
}

// ValidateTableRegistry is a no-op in the SQLite-only edition.
func ValidateTableRegistry(_ context.Context, _ *sql.DB) []string {
	return nil
}
