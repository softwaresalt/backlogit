package cli

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core"
	"github.com/softwaresalt/backlogit/internal/db"
)

func TestU223A16_CLIProjectionNormalizesMissingArtifactSchema(t *testing.T) {
	tests := []struct {
		name          string
		frontmatter   map[string]any
		wantSchema    any
		wantErrorText string
	}{
		{
			name:        "unstamped",
			frontmatter: map[string]any{"id": "223.016-T", "artifact_type": "task"},
			wantSchema:  1,
		},
		{
			name:        "valid",
			frontmatter: map[string]any{"id": "223.016-T", "artifact_type": "task", "artifact_schema": 1},
			wantSchema:  1,
		},
	}

	database, err := db.Open(filepath.Join(t.TempDir(), "projection.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	require.NoError(t, db.EnsureSchema(database))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			detail := buildDetailMap(context.Background(), &core.Workspace{DB: database}, tt.frontmatter, "", "223.016-T")
			assert.Equal(t, tt.wantSchema, detail["artifact_schema"])
		})
	}
}
