//go:build sqlite || sqliteonly

package cmd

import (
	"database/sql"

	_ "modernc.org/sqlite"
)

func openSQLiteDoctorDB(path string) (*sql.DB, error) {
	return sql.Open("sqlite", path)
}
