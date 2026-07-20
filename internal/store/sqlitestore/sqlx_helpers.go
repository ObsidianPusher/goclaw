package sqlitestore

import (
	"database/sql"
	"sync"
	"sync/atomic"

	"github.com/jmoiron/sqlx"
	"github.com/jmoiron/sqlx/reflectx"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// defaultSqlxDB retains the most recently initialized wrapper for legacy callers.
// Store methods should prefer sqlxDBFor(db) so multiple SQLite pools stay isolated.
var defaultSqlxDB atomic.Pointer[sqlx.DB]

// sqlxDBs caches one *sqlx.DB wrapper per underlying *sql.DB pool.
var sqlxDBs sync.Map

func newSQLXDB(db *sql.DB) *sqlx.DB {
	sqlxDB := sqlx.NewDb(db, "sqlite")
	sqlxDB.Mapper = reflectx.NewMapperFunc("db", store.CamelToSnake)
	return sqlxDB
}

// initSqlx wraps an existing *sql.DB with sqlx and configures the json tag mapper.
// The returned *sqlx.DB shares the same connection pool — no new connections are created.
func initSqlx(db *sql.DB) {
	_ = sqlxDBFor(db)
}

func sqlxDBFor(db *sql.DB) *sqlx.DB {
	if db == nil {
		return defaultSqlxDB.Load()
	}
	if existing, ok := sqlxDBs.Load(db); ok {
		sqlxDB := existing.(*sqlx.DB)
		defaultSqlxDB.Store(sqlxDB)
		return sqlxDB
	}
	created := newSQLXDB(db)
	actual, _ := sqlxDBs.LoadOrStore(db, created)
	sqlxDB := actual.(*sqlx.DB)
	defaultSqlxDB.Store(sqlxDB)
	return sqlxDB
}

// SqlxDB returns the package-level *sqlx.DB for use in store methods.
func SqlxDB() *sqlx.DB {
	return defaultSqlxDB.Load()
}
