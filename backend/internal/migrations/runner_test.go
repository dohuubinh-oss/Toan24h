package migrations_test

import (
	"testing"
	"testing/fstest"

	"github.com/modeptrai/exam-model-backend/internal/migrations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadMigrations_EmbeddedFilesValidAndOrdered(t *testing.T) {
	list, err := migrations.LoadMigrations()
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(list), 2)

	for i := 1; i < len(list); i++ {
		assert.Greater(t, list[i].Version, list[i-1].Version, "migrations must be strictly ordered by version")
	}

	for _, m := range list {
		assert.NotEmpty(t, m.Name)
		assert.NotEmpty(t, m.UpSQL)
		assert.NotEmpty(t, m.DownSQL)
	}
}

func TestLoadMigrationsFromFS_ValidationErrors(t *testing.T) {
	t.Run("missing down file returns error", func(t *testing.T) {
		fsys := fstest.MapFS{
			"000001_init.up.sql": {Data: []byte("SELECT 1;")},
		}
		_, err := migrations.LoadMigrationsFromFS(fsys)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing .down.sql")
	})

	t.Run("invalid filename returns error", func(t *testing.T) {
		fsys := fstest.MapFS{
			"invalid.up.sql":   {Data: []byte("SELECT 1;")},
			"invalid.down.sql": {Data: []byte("SELECT 1;")},
		}
		_, err := migrations.LoadMigrationsFromFS(fsys)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid migration filename")
	})
}

func TestRunner_NilDBGuards(t *testing.T) {
	_, err := migrations.Up(nil)
	require.Error(t, err)

	_, err = migrations.Down(nil, 1)
	require.Error(t, err)

	_, err = migrations.Status(nil)
	require.Error(t, err)
}

func TestSplitSQLStatements(t *testing.T) {
	list, err := migrations.LoadMigrations()
	require.NoError(t, err)

	// 000001_initial_schema_guards.up.sql has 2 DO $$ ... END $$; blocks
	stmts001 := migrations.SplitSQLStatements(list[0].UpSQL)
	assert.Len(t, stmts001, 2)

	// 000002_drop_referral_affiliate_columns.up.sql has 4 ALTER TABLE statements
	stmts002 := migrations.SplitSQLStatements(list[1].UpSQL)
	assert.Len(t, stmts002, 4)
}
