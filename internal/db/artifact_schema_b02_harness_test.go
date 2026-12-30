package db

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestU224A02_MergeSyncUsesManifestScanForSkippedPaths(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "merge_sync.go", nil, 0)
	require.NoError(t, err)
	for _, declaration := range file.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "MergeSync" {
			continue
		}
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			if ident, ok := call.Fun.(*ast.Ident); ok {
				assert.NotContains(t, []string{"SkippedArtifactPaths", "scanArtifactFiles"}, ident.Name, "incremental sync must carry skipped paths from its manifest scan")
			}
			return true
		})
		return
	}
	t.Fatal("MergeSync not found")
}

func TestU224A02_ManifestSkippedMatchesRehydrateRouting(t *testing.T) {
	for _, tc := range []struct {
		name     string
		registry string
		want     []string
	}{
		{name: "legacy tasks are not skips"},
		{name: "hidden path explicitly routed", registry: "directories:\n  - path: .private\n", want: []string{".private/bad.md", "queue/bad.md"}},
		{name: "root route includes hidden paths", registry: "directories:\n  - path: .\n", want: []string{".private/bad.md", "other/bad.md", "queue/bad.md", "tasks/legacy.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for _, path := range []string{"queue/bad.md", "tasks/legacy.md", ".private/bad.md", "other/bad.md"} {
				target := filepath.Join(root, filepath.FromSlash(path))
				require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
				require.NoError(t, os.WriteFile(target, []byte("---\nid: [\n---\n"), 0o600))
			}
			if tc.registry != "" {
				require.NoError(t, os.WriteFile(filepath.Join(root, "registry.yaml"), []byte(tc.registry), 0o600))
			}
			manifest, skipped, err := buildManifest(root)
			require.NoError(t, err)
			rehydrateSkipped, err := SkippedArtifactPaths(root)
			require.NoError(t, err)
			want := tc.want
			if tc.registry == "" {
				want = []string{"queue/bad.md"}
			}
			assert.Equal(t, want, skipped)
			assert.Equal(t, rehydrateSkipped, skipped)
			assert.Contains(t, manifest, "queue/bad.md")
			if tc.registry == "" {
				assert.Contains(t, manifest, "tasks/legacy.md")
				assert.NotContains(t, manifest, ".private/bad.md")
			}
		})
	}
}

func TestU224A02_MergeSyncReturnsSkippedPaths(t *testing.T) {
	for _, tc := range []struct {
		name  string
		skips []string
	}{
		{name: "empty", skips: []string{}},
		{name: "invalid candidates", skips: []string{"archive/bad.md", "queue/broken.md", "routed/nested/invalid.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write := func(path, data string) {
				t.Helper()
				target := filepath.Join(root, filepath.FromSlash(path))
				require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
				require.NoError(t, os.WriteFile(target, []byte(data), 0o600))
			}
			write("registry.yaml", "directories:\n  - path: routed\n    condition:\n      status: [active]\n")
			write("queue/good.md", "---\nid: 224.002-T\ntitle: valid\nstatus: active\nartifact_type: task\n---\n")
			write("templates/nested/task.md", "not an artifact\n")
			write("reconcile/report.md", "not an artifact\n")
			for _, path := range tc.skips {
				write(path, "---\nid: [\n---\n")
			}
			for _, dryRun := range []bool{true, false} {
				database := setupB01Database(t)
				result, _, err := MergeSync(t.Context(), root, database, nil, dryRun)
				require.NoError(t, err)
				raw, err := json.Marshal(result)
				require.NoError(t, err)
				var got struct {
					Skipped json.RawMessage `json:"skipped"`
					Count   *int            `json:"skipped_count"`
				}
				require.NoError(t, json.Unmarshal(raw, &got))
				if assert.NotNil(t, got.Count, "dry_run=%v: skipped_count must always be present", dryRun) {
					assert.Equal(t, len(tc.skips), *got.Count)
				}
				if assert.NotEmpty(t, got.Skipped, "dry_run=%v: skipped must always be present", dryRun) {
					var paths []string
					require.NoError(t, json.Unmarshal(got.Skipped, &paths))
					assert.NotNil(t, paths, "skipped must be [] not null")
					assert.ElementsMatch(t, tc.skips, paths)
				}
			}
		})
	}
}

func TestU224A02_RoutedManifestIncrementalSync(t *testing.T) {
	root := t.TempDir()
	database := setupB01Database(t)
	write := func(path, data string) {
		t.Helper()
		target := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
		require.NoError(t, os.WriteFile(target, []byte(data), 0o600))
	}
	artifact := func(id, title string) string {
		return "---\nid: " + id + "\ntitle: " + title + "\nstatus: active\nartifact_type: task\n---\nbody\n"
	}
	const routed = "routed/nested/invalid.md"
	const ignored = "routed/templates/ignored.md"
	write("registry.yaml", "directories:\n  - path: routed\n    condition:\n      status: [active]\n")
	write("queue/stable.md", artifact("224.001-T", "stable"))
	write(routed, "---\nid: [\n---\n")
	write(ignored, "---\nid: [\n---\n")
	write("reports/ignored.md", "---\nid: [\n---\n")
	write("done/unrouted.md", "---\nid: [\n---\n")
	write("stash.jsonl", "")
	write("logs/224.001-T.jsonl", "")
	write("artifact-schema.yaml", "")

	count, skipped, err := RehydrateWithSkipped(t.Context(), root, database)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Equal(t, []string{routed}, skipped)
	manifest, err := BuildManifest(root)
	require.NoError(t, err)
	require.Contains(t, manifest, routed)
	assert.Equal(t, FileKindArtifact, manifest[routed].Kind)
	assert.Empty(t, manifest[routed].ItemID)
	assert.Equal(t, FileKindOther, manifest[ignored].Kind)
	assert.Equal(t, FileKindOther, manifest["reports/ignored.md"].Kind)
	assert.Equal(t, FileKindOther, manifest["done/unrouted.md"].Kind)
	assert.Equal(t, FileKindStash, manifest["stash.jsonl"].Kind)
	assert.Equal(t, FileKindLog, manifest["logs/224.001-T.jsonl"].Kind)
	assert.Equal(t, FileKindConfig, manifest["registry.yaml"].Kind)
	assert.Equal(t, FileKindConfig, manifest["artifact-schema.yaml"].Kind)

	checkSkipped := func(result MergeSyncResult) {
		t.Helper()
		paths, err := SkippedArtifactPaths(root)
		require.NoError(t, err)
		assert.Equal(t, paths, result.Skipped)
		assert.Equal(t, len(paths), result.SkippedCount)
	}
	sync := func(dryRun bool) (MergeSyncResult, map[string]FileEntry) {
		t.Helper()
		result, next, err := MergeSync(t.Context(), root, database, manifest, dryRun)
		require.NoError(t, err)
		require.False(t, result.FallbackUsed, "changes must stay incremental")
		checkSkipped(result)
		if !dryRun {
			manifest = next
		}
		return result, next
	}
	preview, _ := sync(true)
	assert.Empty(t, preview.Changed)
	assert.Equal(t, []string{routed}, preview.Skipped)
	_, err = GetItem(t.Context(), database, "224.002-T")
	require.Error(t, err)

	write(routed, artifact("224.002-T", "repaired"))
	preview, _ = sync(true)
	assert.Equal(t, []SyncEntry{{ID: "224.002-T", Path: routed}}, preview.Changed)
	_, err = GetItem(t.Context(), database, "224.002-T")
	require.Error(t, err, "dry run must not index the repaired file")
	result, _ := sync(false)
	assert.Equal(t, []SyncEntry{{ID: "224.002-T", Path: routed}}, result.Changed)
	assert.Empty(t, result.Skipped)
	item, err := GetItem(t.Context(), database, "224.002-T")
	require.NoError(t, err)
	assert.Equal(t, "repaired", item.Title)

	updatedAt := time.Now().Add(time.Second)
	write(routed, artifact("224.002-T", "modified"))
	require.NoError(t, os.Chtimes(filepath.Join(root, filepath.FromSlash(routed)), updatedAt, updatedAt))
	result, _ = sync(false)
	assert.Equal(t, []SyncEntry{{ID: "224.002-T", Path: routed}}, result.Changed)
	item, err = GetItem(t.Context(), database, "224.002-T")
	require.NoError(t, err)
	assert.Equal(t, "modified", item.Title)

	require.NoError(t, os.Remove(filepath.Join(root, filepath.FromSlash(routed))))
	result, _ = sync(false)
	assert.Equal(t, []SyncEntry{{ID: "224.002-T", Path: routed}}, result.Deleted)
	_, err = GetItem(t.Context(), database, "224.002-T")
	require.Error(t, err)

	write(routed, artifact("224.002-T", "recreated"))
	result, _ = sync(false)
	assert.Equal(t, []SyncEntry{{ID: "224.002-T", Path: routed}}, result.Added)
	_, err = GetItem(t.Context(), database, "224.002-T")
	require.NoError(t, err)

	_, skipped, err = RehydrateWithSkipped(t.Context(), root, database)
	require.NoError(t, err)
	assert.Empty(t, skipped)
	checkSkipped(result)
}

func TestU224A02_ComputeDiffDetectsManifestTransitions(t *testing.T) {
	const path = "routed/item.md"
	stamp := time.Now()
	base := FileEntry{RelPath: path, Kind: FileKindOther, Size: 100, ModTime: stamp}
	artifact := base
	artifact.Kind = FileKindArtifact
	artifact.ItemID = "224.002-T"
	renamed := artifact
	renamed.ItemID = "224.003-T"
	for _, tc := range []struct {
		name string
		old  FileEntry
		new  FileEntry
	}{
		{name: "route added", old: base, new: artifact},
		{name: "route removed", old: artifact, new: base},
		{name: "ID replaced", old: artifact, new: renamed},
		{name: "ID removed", old: artifact, new: FileEntry{RelPath: path, Kind: FileKindArtifact, Size: 100, ModTime: stamp}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			diff := ComputeDiff(map[string]FileEntry{path: tc.old}, map[string]FileEntry{path: tc.new})
			require.Len(t, diff.Changed, 1)
			assert.Equal(t, tc.new.RelPath, diff.Changed[0].RelPath)
			assert.Equal(t, tc.new.Kind, diff.Changed[0].Kind)
			assert.Equal(t, tc.new.ItemID, diff.Changed[0].ItemID)
			assert.Empty(t, diff.Added)
			assert.Empty(t, diff.Deleted)
			assert.Empty(t, diff.Relocated)
		})
	}
}

func TestU224A02_MergeSyncRegistryRouteTransitions(t *testing.T) {
	root := t.TempDir()
	database := setupB01Database(t)
	write := func(path, data string) {
		t.Helper()
		target := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
		require.NoError(t, os.WriteFile(target, []byte(data), 0o600))
	}
	artifact := func(id string) string {
		return "---\nid: " + id + "\ntitle: stable\nstatus: active\nartifact_type: task\n---\n"
	}
	const oldPath = "routed/item.md"
	const newPath = "unused/item.md"
	const registryPath = "registry.yaml"
	const initialRegistry = "directories:\n  - path: routed\n    condition:\n      status: [active]\n"
	const changedRegistry = "directories:\n  - path: unused\n    condition:\n      status: [active]\n"
	write(registryPath, initialRegistry)
	write("queue/stable.md", artifact("224.001-T"))
	write("queue/second.md", artifact("224.004-T"))
	write(oldPath, artifact("224.002-T"))
	write(newPath, artifact("224.003-T"))
	_, _, err := RehydrateWithSkipped(t.Context(), root, database)
	require.NoError(t, err)
	manifest, err := BuildManifest(root)
	require.NoError(t, err)
	assert.Equal(t, FileKindArtifact, manifest[oldPath].Kind)
	assert.Equal(t, FileKindOther, manifest[newPath].Kind)
	_, err = GetItem(t.Context(), database, "224.002-T")
	require.NoError(t, err)
	_, err = GetItem(t.Context(), database, "224.003-T")
	require.Error(t, err)

	registry := filepath.Join(root, registryPath)
	registryStat, err := os.Stat(registry)
	require.NoError(t, err)
	require.Len(t, changedRegistry, len(initialRegistry))
	write(registryPath, changedRegistry)
	require.NoError(t, os.Chtimes(registry, registryStat.ModTime(), registryStat.ModTime()))
	current, err := BuildManifest(root)
	require.NoError(t, err)
	assert.Equal(t, manifest[registryPath], current[registryPath], "registry stat must not drive the diff")
	assert.Equal(t, manifest[oldPath].ModTime, current[oldPath].ModTime)
	assert.Equal(t, manifest[oldPath].Size, current[oldPath].Size)
	assert.Equal(t, manifest[newPath].ModTime, current[newPath].ModTime)
	assert.Equal(t, manifest[newPath].Size, current[newPath].Size)
	assert.Equal(t, FileKindOther, current[oldPath].Kind)
	assert.Empty(t, current[oldPath].ItemID)
	assert.Equal(t, FileKindArtifact, current[newPath].Kind)
	assert.Equal(t, "224.003-T", current[newPath].ItemID)

	preview, _, err := MergeSync(t.Context(), root, database, manifest, true)
	require.NoError(t, err)
	assert.False(t, preview.FallbackUsed)
	assert.Equal(t, []SyncEntry{{ID: "224.002-T", Path: oldPath}}, preview.Deleted)
	assert.Equal(t, []SyncEntry{{ID: "224.003-T", Path: newPath}}, preview.Changed)
	_, err = GetItem(t.Context(), database, "224.002-T")
	require.NoError(t, err, "dry run must preserve the old index entry")
	_, err = GetItem(t.Context(), database, "224.003-T")
	require.Error(t, err, "dry run must not index the newly routed artifact")

	result, next, err := MergeSync(t.Context(), root, database, manifest, false)
	require.NoError(t, err)
	assert.False(t, result.FallbackUsed)
	assert.Equal(t, preview.Deleted, result.Deleted)
	assert.Equal(t, preview.Changed, result.Changed)
	_, err = GetItem(t.Context(), database, "224.002-T")
	require.Error(t, err, "removed route must delete the stale SQLite item")
	_, err = GetItem(t.Context(), database, "224.003-T")
	require.NoError(t, err, "added route must index the existing file")
	_, err = GetItem(t.Context(), database, "224.001-T")
	require.NoError(t, err)
	result, _, err = MergeSync(t.Context(), root, database, next, false)
	require.NoError(t, err)
	assert.Empty(t, result.Changed)
	assert.Empty(t, result.Deleted)
}

func TestU224A02_MergeSyncArtifactIDTransition(t *testing.T) {
	root := t.TempDir()
	database := setupB01Database(t)
	const path = "queue/item.md"
	target := filepath.Join(root, filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	artifact := func(id string) string {
		return "---\nid: " + id + "\ntitle: stable\nstatus: active\nartifact_type: task\n---\n"
	}
	require.NoError(t, os.WriteFile(target, []byte(artifact("224.002-T")), 0o600))
	_, _, err := RehydrateWithSkipped(t.Context(), root, database)
	require.NoError(t, err)
	manifest, err := BuildManifest(root)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(target, []byte(artifact("224.003-T")), 0o600))
	require.NoError(t, os.Chtimes(target, manifest[path].ModTime, manifest[path].ModTime))
	current, err := BuildManifest(root)
	require.NoError(t, err)
	assert.Equal(t, manifest[path].ModTime, current[path].ModTime)
	assert.Equal(t, manifest[path].Size, current[path].Size)

	result, _, err := MergeSync(t.Context(), root, database, manifest, false)
	require.NoError(t, err)
	assert.False(t, result.FallbackUsed)
	assert.Equal(t, []SyncEntry{{ID: "224.002-T", Path: path}}, result.Deleted)
	assert.Equal(t, []SyncEntry{{ID: "224.003-T", Path: path}}, result.Changed)
	_, err = GetItem(t.Context(), database, "224.002-T")
	require.Error(t, err)
	_, err = GetItem(t.Context(), database, "224.003-T")
	require.NoError(t, err)
}

func TestU224A02_MergeSyncPreservesIDClaimedByAnotherRoute(t *testing.T) {
	root := t.TempDir()
	database := setupB01Database(t)
	write := func(path, data string) {
		t.Helper()
		target := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
		require.NoError(t, os.WriteFile(target, []byte(data), 0o600))
	}
	const id = "224.002-T"
	artifact := func(title string) string {
		return "---\nid: " + id + "\ntitle: " + title + "\nstatus: active\nartifact_type: task\n---\n"
	}
	write("registry.yaml", "directories:\n  - path: routed\n")
	write("queue/stable.md", "---\nid: 224.001-T\ntitle: stable\nstatus: active\nartifact_type: task\n---\n")
	for _, path := range []string{"notes/one.md", "notes/two.md", "notes/three.md"} {
		write(path, "not an artifact\n")
	}
	write("routed/item.md", artifact("old"))
	write("unused/item.md", artifact("replacement"))
	_, _, err := RehydrateWithSkipped(t.Context(), root, database)
	require.NoError(t, err)
	manifest, err := BuildManifest(root)
	require.NoError(t, err)

	write("registry.yaml", "directories:\n  - path: unused\n")
	preview, _, err := MergeSync(t.Context(), root, database, manifest, true)
	require.NoError(t, err)
	assert.Empty(t, preview.Deleted, "the ID is still claimed by the newly routed valid file")
	result, _, err := MergeSync(t.Context(), root, database, manifest, false)
	require.NoError(t, err)
	assert.False(t, result.FallbackUsed)
	assert.Empty(t, result.Deleted, "the ID is still claimed by the newly routed file")
	assert.Equal(t, []SyncEntry{{ID: id, Path: "unused/item.md"}}, result.Changed)
	item, err := GetItem(t.Context(), database, id)
	require.NoError(t, err)
	assert.Equal(t, "replacement", item.Title)
}

func TestU224A02_MergeSyncInvalidReplacementRemovesStaleID(t *testing.T) {
	for _, tc := range []struct {
		name        string
		preexisting bool
	}{
		{name: "existing file becomes routed", preexisting: true},
		{name: "new routed file is added"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			database := setupB01Database(t)
			write := func(path, data string) {
				t.Helper()
				target := filepath.Join(root, filepath.FromSlash(path))
				require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
				require.NoError(t, os.WriteFile(target, []byte(data), 0o600))
			}
			const id = "224.002-T"
			const oldPath = "routed/item.md"
			const newPath = "unused/item.md"
			const registry = "registry.yaml"
			artifact := func(title string) string {
				return "---\nid: " + id + "\ntitle: " + title + "\nstatus: active\nartifact_type: task\n---\n"
			}
			write(registry, "directories:\n  - path: routed\n")
			write("queue/stable.md", "---\nid: 224.001-T\ntitle: stable\nstatus: active\nartifact_type: task\n---\n")
			for _, path := range []string{"notes/one.md", "notes/two.md", "notes/three.md", "notes/four.md"} {
				write(path, "not an artifact\n")
			}
			write(oldPath, artifact("stale"))
			if tc.preexisting {
				write(newPath, artifact("not routed"))
			}
			_, _, err := RehydrateWithSkipped(t.Context(), root, database)
			require.NoError(t, err)
			manifest, err := BuildManifest(root)
			require.NoError(t, err)
			if tc.preexisting {
				assert.Equal(t, FileKindOther, manifest[newPath].Kind)
			}

			write(registry, "directories:\n  - path: unused\n")
			write(newPath, "---\nid: "+id+"\nstatus: active\nartifact_type: task\n---\n")
			current, err := BuildManifest(root)
			require.NoError(t, err)
			assert.Equal(t, id, current[newPath].ItemID, "frontmatter ID alone must not protect a stale indexed ID")
			preview, _, err := MergeSync(t.Context(), root, database, manifest, true)
			require.NoError(t, err)
			assert.False(t, preview.FallbackUsed)
			assert.Equal(t, []SyncEntry{{ID: id, Path: oldPath}}, preview.Deleted)
			assert.Equal(t, []string{newPath}, preview.Skipped)
			assert.Equal(t, 1, preview.SkippedCount)
			item, err := GetItem(t.Context(), database, id)
			require.NoError(t, err)
			assert.Equal(t, "stale", item.Title, "dry run must preserve the indexed item")

			result, next, err := MergeSync(t.Context(), root, database, manifest, false)
			require.NoError(t, err)
			assert.False(t, result.FallbackUsed)
			assert.Equal(t, preview.Deleted, result.Deleted)
			assert.Equal(t, preview.Skipped, result.Skipped)
			assert.Equal(t, 1, result.SkippedCount)
			_, err = GetItem(t.Context(), database, id)
			require.Error(t, err, "an invalid replacement must not retain the stale index row")

			write(newPath, artifact("repaired"))
			result, _, err = MergeSync(t.Context(), root, database, next, false)
			require.NoError(t, err)
			assert.False(t, result.FallbackUsed)
			assert.Empty(t, result.Skipped)
			assert.Empty(t, result.Deleted)
			if tc.preexisting {
				assert.Equal(t, []SyncEntry{{ID: id, Path: newPath}}, result.Changed)
			} else {
				assert.Equal(t, []SyncEntry{{ID: id, Path: newPath}}, result.Added)
			}
			item, err = GetItem(t.Context(), database, id)
			require.NoError(t, err)
			assert.Equal(t, "repaired", item.Title)
		})
	}
}
