//go:build !sqlite && !sqliteonly

package cmd

import (
	"database/sql"
	"fmt"
)

func openSQLiteDoctorDB(_ string) (*sql.DB, error) {
	return nil, fmt.Errorf("sqlite support not compiled in")
}
