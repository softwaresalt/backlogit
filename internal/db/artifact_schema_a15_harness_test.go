package db_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/db"
)

func TestU223A15_ArtifactSchemaIndexColumns(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(filepath.Join(t.TempDir(), "legacy.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })

	_, err = database.Exec(`CREATE TABLE items (
		id TEXT PRIMARY KEY,
		title TEXT NOT NULL,
		status TEXT NOT NULL,
		artifact_type TEXT NOT NULL,
		parent_id TEXT,
		sprint TEXT,
		priority TEXT,
		description TEXT,
		custom_fields TEXT,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		assigned_to TEXT,
		owner TEXT,
		labels TEXT,
		dependencies TEXT,
		"references" TEXT,
		"commit" TEXT,
		level INTEGER,
		hierarchy_path TEXT
	)`)
	require.NoError(t, err)
	require.NoError(t, db.EnsureSchema(database), "an old items table must upgrade")

	columns := artifactSchemaColumns(t, database)
	assert.Equal(t, "INTEGER", columns["artifact_schema"].Type)
	assert.Equal(t, "1", columns["artifact_schema"].DefaultValue)
	assert.Equal(t, "TEXT", columns["artifact_schema_error"].Type)
	if _, ok := columns["artifact_schema"]; !ok {
		return
	}
	if _, ok := columns["artifact_schema_error"]; !ok {
		return
	}

	_, err = database.Exec(`INSERT INTO items (
		id, title, status, artifact_type, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?)`,
		"223.015-T", "legacy row", "queued", "task", "2026-12-25T00:00:00Z", "2026-12-25T00:00:00Z")
	require.NoError(t, err)

	artifact, err := db.GetItem(ctx, database, "223.015-T")
	require.NoError(t, err)
	assert.Equal(t, 1, artifact.ArtifactSchema, "a pre-sync legacy row must read as schema 1")

	_, err = database.Exec(`UPDATE items SET artifact_schema = NULL, artifact_schema_error = ? WHERE id = ?`,
		"artifact_schema must be a positive integer", "223.015-T")
	require.NoError(t, err)

	artifact, err = db.GetItem(ctx, database, "223.015-T")
	require.NoError(t, err)
	assert.Zero(t, artifact.ArtifactSchema, "NULL must not be silently read as schema 1")
	assert.NotEmpty(t, artifact.ArtifactSchemaError)
}

type artifactSchemaColumn struct {
	Type         string
	DefaultValue string
}

func artifactSchemaColumns(t *testing.T, database *sql.DB) map[string]artifactSchemaColumn {
	t.Helper()
	rows, err := database.Query(`PRAGMA table_info(items)`)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, rows.Close()) })

	columns := make(map[string]artifactSchemaColumn)
	for rows.Next() {
		var cid int
		var name, columnType string
		var notNull, primaryKey int
		var defaultValue sql.NullString
		require.NoError(t, rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey))
		columns[name] = artifactSchemaColumn{
			Type:         columnType,
			DefaultValue: defaultValue.String,
		}
	}
	require.NoError(t, rows.Err())
	return columns
}
