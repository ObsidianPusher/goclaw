//go:build !sqliteonly

package cmd

func defaultStorageBackend() string {
	return "postgres"
}
