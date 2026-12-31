package database

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pterodactyl/wings/config"
)

// The settings of the database must survive the connection being replaced.
func TestPragmasApplyToEveryConnection(t *testing.T) {
	config.Set(&config.Configuration{
		AuthenticationToken: "test-token",
		System:              config.SystemConfiguration{RootDirectory: t.TempDir()},
	})
	require.NoError(t, Initialize())
	sql, err := Instance().DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sql.Close() })

	check := func() {
		t.Helper()
		var mode string
		var synchronous, timeout int
		require.NoError(t, sql.QueryRow("PRAGMA journal_mode").Scan(&mode))
		require.NoError(t, sql.QueryRow("PRAGMA synchronous").Scan(&synchronous))
		require.NoError(t, sql.QueryRow("PRAGMA busy_timeout").Scan(&timeout))
		require.Equal(t, "wal", mode)
		require.Equal(t, 1, synchronous)
		require.Equal(t, 5000, timeout)
	}
	check()

	// Replace the connection, like it is after an hour.
	sql.SetConnMaxLifetime(time.Nanosecond)
	time.Sleep(time.Millisecond)
	check()
}
