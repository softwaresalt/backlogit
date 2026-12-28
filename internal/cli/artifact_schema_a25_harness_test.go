package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
)

func TestU223A25_CommandWritersWaitForLifecycleThenGateRequirement(t *testing.T) {
	tests := []struct {
		name string
		run  func(string, string) error
	}{
		{
			name: "doctor repair",
			run: func(root, _ string) error {
				return executeA25Command(root, "doctor", "--fix-orphans")
			},
		},
		{
			name: "move",
			run: func(root, id string) error {
				return executeA25Command(root, "move", id, "--status", "active")
			},
		},
		{
			name: "import",
			run: func(root, _ string) error {
				source := filepath.Join(root, "source")
				return executeA25Command(root, "migrate", "--source", source, "--adapter", "backlog-md")
			},
		},
		{
			name: "delete",
			run: func(root, id string) error {
				return executeA25Command(root, "delete", id, "--force")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, ws := setupA25CommandWorkspace(t)
			artifact, err := core.CreateArtifact(t.Context(), ws, "A25 command writer target", "feature")
			require.NoError(t, err)

			_, unlockLifecycle, err := core.LockArtifactMutationLifecycle(t.Context(), ws)
			require.NoError(t, err)
			held := true
			t.Cleanup(func() {
				if held {
					require.NoError(t, unlockLifecycle())
				}
			})

			opsRoot := filepath.Join(core.WorkspaceStorageRoot(root), "ops")
			require.NoError(t, os.MkdirAll(opsRoot, 0o755))
			journalPath := filepath.Join(
				opsRoot,
				"shipment-operation-0123456789abcdef0123456789abcdef.json",
			)
			require.NoError(t, os.WriteFile(journalPath, []byte("{invalid pending journal"), 0o644))
			prepareA25ImportSource(t, root)
			before := snapshotA25CommandState(t, root)

			result := make(chan error, 1)
			go func() {
				result <- tt.run(root, artifact.ID)
			}()

			select {
			case earlyErr := <-result:
				t.Fatalf("writer completed before lifecycle lock release: %v", earlyErr)
			case <-time.After(300 * time.Millisecond):
			}

			require.NoError(t, os.WriteFile(
				filepath.Join(core.WorkspaceStorageRoot(root), config.ArtifactSchemaRecordFilename),
				[]byte("contract_format: \"1\"\nartifact_schema: 2\n"),
				0o600,
			))
			require.NoError(t, unlockLifecycle())
			held = false

			select {
			case err = <-result:
				require.ErrorIs(t, err, blerrors.ErrWorkspaceSchemaUnsupported)
			case <-time.After(2 * time.Second):
				t.Fatal("writer did not finish after lifecycle lock release")
			}

			assert.Equal(t, before, snapshotA25CommandState(t, root),
				"workspace requirement refusal must leave writer state byte-identical")
		})
	}
}

func prepareA25ImportSource(t *testing.T, root string) {
	t.Helper()

	source := filepath.Join(root, "source")
	require.NoError(t, os.MkdirAll(filepath.Join(source, "tasks"), 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(source, "config.yml"),
		[]byte("project_name: A25\ndefault_status: To Do\nstatuses: [\"To Do\", \"In Progress\", \"Done\"]\n"),
		0o644,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(source, "tasks", "a25-1 - Imported.md"),
		[]byte("---\nid: A25-1\ntitle: Imported\nstatus: To Do\n---\n\nA25 import\n"),
		0o644,
	))
}

func setupA25CommandWorkspace(t *testing.T) (string, *core.Workspace) {
	t.Helper()

	root := t.TempDir()
	storageRoot := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(storageRoot, 0o755))
	require.NoError(t, config.WriteDefaults(storageRoot))

	ws, err := core.NewWorkspace(context.Background(), root)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, ws.Close())
	})
	return root, ws
}

func executeA25Command(root string, args ...string) error {
	cmd := NewRootCommand()
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	cmd.SetArgs(append([]string{"--cwd", root}, args...))
	return cmd.Execute()
}

func snapshotA25CommandState(t *testing.T, root string) map[string]string {
	t.Helper()

	state := make(map[string]string)
	for _, name := range []string{"queue", "archive", "ops", "logs"} {
		dir := filepath.Join(core.WorkspaceStorageRoot(root), name)
		err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				if errors.Is(walkErr, os.ErrNotExist) {
					return nil
				}
				return walkErr
			}
			if entry.IsDir() || strings.Contains(filepath.Base(path), ".lock") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			state[relative] = string(data)
			return nil
		})
		require.NoError(t, err)
	}
	return state
}
