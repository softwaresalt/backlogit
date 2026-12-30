package db_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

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

func TestR2MergeSyncRelocationRefreshesUnchangedDuplicateWinner(t *testing.T) {
	root := t.TempDir()
	database := setupTestDB(t)
	ctx := context.Background()
	const id = "001-F"
	const survivor = "queue/survivor.md"
	const oldPath = "queue/z/old.md"
	const newPath = "archive/old.md"
	writeR2DuplicateArtifact(t, root, survivor, id, "Survivor", "002-F")
	writeR2DuplicateArtifact(t, root, oldPath, id, "Old", "003-F")
	for _, name := range []string{"one", "two", "three", "four"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, name+".txt"), []byte(name), 0o600))
	}
	_, manifest, err := db.RehydrateWithManifest(ctx, root, database)
	require.NoError(t, err)
	requireR2DuplicateWinner(t, database, id, "Old", "")

	target := filepath.Join(root, filepath.FromSlash(newPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	require.NoError(t, os.Rename(filepath.Join(root, filepath.FromSlash(oldPath)), target))
	current, err := db.BuildManifest(root)
	require.NoError(t, err)
	diff := db.ComputeDiff(manifest, current)
	require.Len(t, diff.Relocated, 1)
	require.Equal(t, oldPath, diff.Relocated[0].OldPath)
	require.Equal(t, newPath, diff.Relocated[0].NewPath)
	assert.Empty(t, diff.Deleted)

	result, _, err := db.MergeSync(ctx, root, database, manifest, false)
	require.NoError(t, err)
	assert.False(t, result.FallbackUsed)
	assert.Equal(t, []db.SyncEntry{{ID: id, Path: newPath}}, result.Relocated)
	assert.Empty(t, result.Deleted)
	requireR2DuplicateWinner(t, database, id, "Survivor", "002-F")
	_, _, err = db.RehydrateWithManifest(ctx, root, database)
	require.NoError(t, err)
	requireR2DuplicateWinner(t, database, id, "Survivor", "")
}

func TestR2MergeSyncDuplicateWinnerMatchesWalkDir(t *testing.T) {
	for _, operation := range []string{"unchanged survivors after deletion", "changed sources in same batch"} {
		t.Run(operation, func(t *testing.T) {
			root := t.TempDir()
			database := setupTestDB(t)
			ctx := context.Background()
			const id = "001-F"
			const nested = "queue/a/x.md"
			const flat = "queue/a.md"
			const oldPath = "queue/z/old.md"
			writeR2DuplicateArtifact(t, root, nested, id, "Nested", "002-F")
			writeR2DuplicateArtifact(t, root, flat, id, "Flat", "003-F")
			writeR2DuplicateArtifact(t, root, oldPath, id, "Old", "004-F")
			for _, name := range []string{"one", "two", "three", "four", "five"} {
				require.NoError(t, os.WriteFile(filepath.Join(root, name+".txt"), []byte(name), 0o600))
			}
			_, manifest, err := db.RehydrateWithManifest(ctx, root, database)
			require.NoError(t, err)
			requireR2DuplicateWinner(t, database, id, "Old", "")

			expected := "Flat"
			if operation == "unchanged survivors after deletion" {
				require.NoError(t, os.Remove(filepath.Join(root, filepath.FromSlash(oldPath))))
				// The flat file follows the directory named a in WalkDir, despite
				// sorting before a/x.md when comparing raw path strings.
			} else {
				expected = "Flat changed"
				for _, source := range []struct{ path, title, target string }{
					{nested, "Nested changed", "002-F"}, {flat, expected, "003-F"},
				} {
					writeR2DuplicateArtifact(t, root, source.path, id, source.title, source.target)
					stamp := manifest[source.path].ModTime.Add(time.Second)
					target := filepath.Join(root, filepath.FromSlash(source.path))
					require.NoError(t, os.Chtimes(target, stamp, stamp))
				}
				require.NoError(t, os.WriteFile(filepath.Join(root, filepath.FromSlash(oldPath)), []byte("---\nid: 005-F\ntitle: Other\nstatus: queued\nartifact_type: feature\n---\n"), 0o600))
			}
			current, err := db.BuildManifest(root)
			require.NoError(t, err)
			diff := db.ComputeDiff(manifest, current)
			if operation == "unchanged survivors after deletion" {
				require.Len(t, diff.Deleted, 1)
				assert.Empty(t, diff.Changed)
			} else {
				require.Len(t, diff.Changed, 3)
			}
			result, _, err := db.MergeSync(ctx, root, database, manifest, false)
			require.NoError(t, err)
			assert.False(t, result.FallbackUsed)
			requireR2DuplicateWinner(t, database, id, expected, "003-F")
			_, _, err = db.RehydrateWithManifest(ctx, root, database)
			require.NoError(t, err)
			requireR2DuplicateWinner(t, database, id, expected, "")
		})
	}
}

func TestR2MergeSyncEarlierDuplicateChangePreservesUnchangedWinner(t *testing.T) {
	for _, operation := range []string{"edited", "added"} {
		t.Run(operation, func(t *testing.T) {
			root := t.TempDir()
			database := setupTestDB(t)
			ctx := context.Background()
			const id = "001-F"
			const earlier = "queue/a.md"
			const later = "queue/z.md"
			for _, name := range []string{"one", "two", "three", "four", "five"} {
				require.NoError(t, os.WriteFile(filepath.Join(root, name+".txt"), []byte(name), 0o600))
			}
			if operation == "edited" {
				writeR2DuplicateArtifact(t, root, earlier, id, "Earlier", "003-F")
			}
			writeR2DuplicateArtifact(t, root, later, id, "Later", "003-F")
			_, manifest, err := db.RehydrateWithManifest(ctx, root, database)
			require.NoError(t, err)
			requireR2DuplicateWinner(t, database, id, "Later", "003-F")

			writeR2DuplicateArtifact(t, root, earlier, id, "Earlier changed", "002-F")
			if operation == "edited" {
				stamp := manifest[earlier].ModTime.Add(time.Second)
				target := filepath.Join(root, filepath.FromSlash(earlier))
				require.NoError(t, os.Chtimes(target, stamp, stamp))
			}
			current, err := db.BuildManifest(root)
			require.NoError(t, err)
			assert.Equal(t, manifest[later], current[later], "winner must be unchanged")
			diff := db.ComputeDiff(manifest, current)
			assert.Empty(t, diff.Deleted)
			assert.Empty(t, diff.Relocated)
			if operation == "edited" {
				require.Len(t, diff.Changed, 1)
				assert.Equal(t, earlier, diff.Changed[0].RelPath)
				assert.Empty(t, diff.Added)
			} else {
				require.Len(t, diff.Added, 1)
				assert.Equal(t, earlier, diff.Added[0].RelPath)
				assert.Empty(t, diff.Changed)
			}

			preview, _, err := db.MergeSync(ctx, root, database, manifest, true)
			require.NoError(t, err)
			assert.False(t, preview.FallbackUsed)
			requireR2DuplicateWinner(t, database, id, "Later", "003-F")
			result, next, err := db.MergeSync(ctx, root, database, manifest, false)
			require.NoError(t, err)
			assert.False(t, result.FallbackUsed)
			if operation == "edited" {
				assert.Equal(t, []db.SyncEntry{{ID: id, Path: earlier}}, result.Changed)
			} else {
				assert.Equal(t, []db.SyncEntry{{ID: id, Path: earlier}}, result.Added)
			}
			requireR2DuplicateWinner(t, database, id, "Later", "003-F")
			_, _, err = db.MergeSync(ctx, root, database, next, false)
			require.NoError(t, err)
			requireR2DuplicateWinner(t, database, id, "Later", "003-F")
			_, _, err = db.RehydrateWithManifest(ctx, root, database)
			require.NoError(t, err)
			requireR2DuplicateWinner(t, database, id, "Later", "")
		})
	}
}

func TestR2MergeSyncInPlaceInvalidationRefreshesEarlierDuplicate(t *testing.T) {
	for _, earlierChange := range []string{"unchanged", "unchanged metadata", "edited", "added"} {
		t.Run(earlierChange, func(t *testing.T) {
			root := t.TempDir()
			database := setupTestDB(t)
			ctx := context.Background()
			const id = "001-F"
			const earlier = "queue/a.md"
			const winner = "queue/z.md"
			for _, name := range []string{"one", "two", "three", "four", "five"} {
				require.NoError(t, os.WriteFile(filepath.Join(root, name+".txt"), []byte(name), 0o600))
			}
			if earlierChange != "added" {
				writeR2DuplicateArtifact(t, root, earlier, id, "Earlier", "002-F")
			}
			writeR2DuplicateArtifact(t, root, winner, id, "Winner", "003-F")
			_, manifest, err := db.RehydrateWithManifest(ctx, root, database)
			require.NoError(t, err)
			requireR2DuplicateWinner(t, database, id, "Winner", "")

			if earlierChange == "edited" || earlierChange == "added" {
				writeR2DuplicateArtifact(t, root, earlier, id, "Earlier changed", "002-F")
				if earlierChange == "edited" {
					stamp := manifest[earlier].ModTime.Add(time.Second)
					target := filepath.Join(root, filepath.FromSlash(earlier))
					require.NoError(t, os.Chtimes(target, stamp, stamp))
				}
			}
			// Keep the ID extractable while invalidating the typed artifact.
			invalid := "---\nid: " + id + "\nstatus: queued\nartifact_type: feature\n---\n"
			stamp := manifest[winner].ModTime.Add(time.Second)
			if earlierChange == "unchanged metadata" {
				invalid = "---\nid: " + id + "\ntitle: 123456\nstatus: queued\nartifact_type: feature\ndependencies:\n  - id: 003-F\n    type: blocks\nlinks:\n  - target_id: 003-F\n    link_type: related_to\n---\n"
				stamp = manifest[winner].ModTime
			}
			target := filepath.Join(root, filepath.FromSlash(winner))
			require.NoError(t, os.WriteFile(target, []byte(invalid), 0o600))
			require.NoError(t, os.Chtimes(target, stamp, stamp))
			current, err := db.BuildManifest(root)
			require.NoError(t, err)
			require.Equal(t, id, current[winner].ItemID)
			diff := db.ComputeDiff(manifest, current)
			require.False(t, diffContainsR2Path(diff.Deleted, winner))
			if earlierChange == "unchanged metadata" {
				require.Equal(t, manifest[winner], current[winner])
				assert.Empty(t, diff.Changed)
			} else {
				require.True(t, diffContainsR2Path(diff.Changed, winner))
			}

			preview, _, err := db.MergeSync(ctx, root, database, manifest, true)
			require.NoError(t, err)
			assert.False(t, preview.FallbackUsed)
			assert.Equal(t, []string{winner}, preview.Skipped)
			requireR2DuplicateWinner(t, database, id, "Winner", "")
			result, next, err := db.MergeSync(ctx, root, database, manifest, false)
			require.NoError(t, err)
			assert.False(t, result.FallbackUsed)
			assert.Equal(t, []string{winner}, result.Skipped)
			assert.Empty(t, result.Deleted)
			expected := "Earlier"
			if earlierChange == "edited" || earlierChange == "added" {
				expected = "Earlier changed"
			}
			requireR2DuplicateWinner(t, database, id, expected, "002-F")
			_, _, err = db.MergeSync(ctx, root, database, next, false)
			require.NoError(t, err)
			requireR2DuplicateWinner(t, database, id, expected, "002-F")
			_, _, err = db.RehydrateWithManifest(ctx, root, database)
			require.NoError(t, err)
			requireR2DuplicateWinner(t, database, id, expected, "")
		})
	}
}

func TestR2MergeSyncRemovedWinnerCannotBeOverwrittenByEarlierUpsert(t *testing.T) {
	for _, operation := range []string{"deleted", "relocated"} {
		t.Run(operation, func(t *testing.T) {
			root := t.TempDir()
			database := setupTestDB(t)
			ctx := context.Background()
			const id = "001-F"
			const earlier = "queue/a.md"
			const survivor = "queue/m.md"
			const winner = "queue/z.md"
			const relocated = "archive/z.md"
			for _, name := range []string{"one", "two", "three", "four", "five"} {
				require.NoError(t, os.WriteFile(filepath.Join(root, name+".txt"), []byte(name), 0o600))
			}
			writeR2DuplicateArtifact(t, root, earlier, id, "Earlier", "002-F")
			writeR2DuplicateArtifact(t, root, survivor, id, "Survivor", "003-F")
			writeR2DuplicateArtifact(t, root, winner, id, "Winner", "004-F")
			_, manifest, err := db.RehydrateWithManifest(ctx, root, database)
			require.NoError(t, err)
			requireR2DuplicateWinner(t, database, id, "Winner", "")
			writeR2DuplicateArtifact(t, root, earlier, id, "Earlier changed", "002-F")
			stamp := manifest[earlier].ModTime.Add(time.Second)
			target := filepath.Join(root, filepath.FromSlash(earlier))
			require.NoError(t, os.Chtimes(target, stamp, stamp))
			if operation == "deleted" {
				require.NoError(t, os.Remove(filepath.Join(root, filepath.FromSlash(winner))))
			} else {
				target = filepath.Join(root, filepath.FromSlash(relocated))
				require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
				require.NoError(t, os.Rename(filepath.Join(root, filepath.FromSlash(winner)), target))
			}
			current, err := db.BuildManifest(root)
			require.NoError(t, err)
			diff := db.ComputeDiff(manifest, current)
			require.True(t, diffContainsR2Path(diff.Changed, earlier))
			if operation == "deleted" {
				require.True(t, diffContainsR2Path(diff.Deleted, winner))
			} else {
				require.Len(t, diff.Relocated, 1)
			}
			result, _, err := db.MergeSync(ctx, root, database, manifest, false)
			require.NoError(t, err)
			assert.False(t, result.FallbackUsed)
			requireR2DuplicateWinner(t, database, id, "Survivor", "003-F")
			_, _, err = db.RehydrateWithManifest(ctx, root, database)
			require.NoError(t, err)
			requireR2DuplicateWinner(t, database, id, "Survivor", "")
		})
	}
}

func diffContainsR2Path(entries []db.FileEntry, path string) bool {
	for _, entry := range entries {
		if entry.RelPath == path {
			return true
		}
	}
	return false
}

func writeR2DuplicateArtifact(t *testing.T, root, path, id, title, target string) {
	t.Helper()
	absPath := filepath.Join(root, filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(absPath), 0o755))
	data := "---\nid: " + id + "\ntitle: " + title + "\nstatus: queued\nartifact_type: feature\ndependencies:\n  - id: " + target + "\n    type: blocks\nlinks:\n  - target_id: " + target + "\n    link_type: related_to\n---\n"
	require.NoError(t, os.WriteFile(absPath, []byte(data), 0o600))
}

func requireR2DuplicateWinner(t *testing.T, database *sql.DB, id, title, target string) {
	t.Helper()
	ctx := context.Background()
	item, err := db.GetItem(ctx, database, id)
	require.NoError(t, err)
	assert.Equal(t, title, item.Title)
	if target == "" {
		return
	}
	deps, err := db.GetDependencies(ctx, database, id)
	require.NoError(t, err)
	require.Len(t, deps, 1)
	assert.Equal(t, target, deps[0].DependsOn)
	links, err := db.GetLinks(ctx, database, id)
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, target, links[0].TargetID)
}
