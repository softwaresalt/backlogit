package db_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/db"
)

func TestR2ManifestLegacyFallbackMatchesRehydrate(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"queue", "archive", "tasks", "done", "active", "blocked"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, dir), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, dir, "item.md"), []byte("---\nid: "+dir+"\ntitle: Item\nstatus: queued\nartifact_type: task\n---\n"), 0o600))
	}
	manifest, err := db.BuildManifest(root)
	require.NoError(t, err)
	for _, dir := range []string{"queue", "archive", "tasks"} {
		assert.Equal(t, db.FileKindArtifact, manifest[dir+"/item.md"].Kind, dir)
	}
	for _, dir := range []string{"done", "active", "blocked"} {
		assert.Equal(t, db.FileKindOther, manifest[dir+"/item.md"].Kind, dir)
	}
	database := setupTestDB(t)
	_, _, err = db.RehydrateWithManifest(context.Background(), root, database)
	require.NoError(t, err)
	for _, dir := range []string{"done", "active", "blocked"} {
		_, err = db.GetItem(context.Background(), database, dir)
		assert.Error(t, err, dir)
	}
}

func TestR2MergeSyncRefreshesUnchangedSurvivingDuplicate(t *testing.T) {
	for _, operation := range []string{"remove", "exclude"} {
		t.Run(operation, func(t *testing.T) {
			root := t.TempDir()
			database := setupTestDB(t)
			ctx := context.Background()
			require.NoError(t, os.MkdirAll(filepath.Join(root, "queue"), 0o755))
			require.NoError(t, os.MkdirAll(filepath.Join(root, "routed"), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(root, "registry.yaml"), []byte("directories:\n  - path: routed\n"), 0o600))
			for _, name := range []string{"notes.txt", "extra.txt"} {
				require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(name), 0o600))
			}
			write := func(path, title, target string) {
				t.Helper()
				data := "---\nid: 001-F\ntitle: " + title + "\nstatus: queued\nartifact_type: feature\ndependencies:\n  - id: " + target + "\n    type: blocks\nlinks:\n  - target_id: " + target + "\n    link_type: related_to\n---\n"
				require.NoError(t, os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(data), 0o600))
			}
			write("queue/survivor.md", "Survivor", "002-F")
			write("routed/old.md", "Removed", "003-F")
			_, manifest, err := db.RehydrateWithManifest(ctx, root, database)
			require.NoError(t, err)
			// Establish the removed source as the winner independently of map order.
			write("routed/old.md", "Removed", "003-F")
			_, _, err = db.MergeSync(ctx, root, database, manifest, false)
			require.NoError(t, err)
			item, err := db.GetItem(ctx, database, "001-F")
			require.NoError(t, err)
			require.Equal(t, "Removed", item.Title)
			// Build a fresh manifest so only the old source changes in this cycle.
			manifest, err = db.BuildManifest(root)
			require.NoError(t, err)
			if operation == "remove" {
				require.NoError(t, os.Remove(filepath.Join(root, "routed", "old.md")))
			} else {
				require.NoError(t, os.WriteFile(filepath.Join(root, "registry.yaml"), []byte("directories:\n  - path: queue\n"), 0o600))
			}
			result, _, err := db.MergeSync(ctx, root, database, manifest, false)
			require.NoError(t, err)
			assert.False(t, result.FallbackUsed)
			assert.Empty(t, result.Deleted)
			item, err = db.GetItem(ctx, database, "001-F")
			require.NoError(t, err)
			assert.Equal(t, "Survivor", item.Title)
			deps, err := db.GetDependencies(ctx, database, "001-F")
			require.NoError(t, err)
			require.Len(t, deps, 1)
			assert.Equal(t, "002-F", deps[0].DependsOn)
			links, err := db.GetLinks(ctx, database, "001-F")
			require.NoError(t, err)
			require.Len(t, links, 1)
			assert.Equal(t, "002-F", links[0].TargetID)
		})
	}
}
