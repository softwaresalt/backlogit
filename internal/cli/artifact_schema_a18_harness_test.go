package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
)

func TestU223A18_InitWritesRequirementOnlyWithNewConfig(t *testing.T) {
	root := t.TempDir()
	command := NewRootCommand()
	command.SetOut(new(bytes.Buffer))
	command.SetErr(new(bytes.Buffer))
	command.SetArgs([]string{"init", "--cwd", root})
	require.NoError(t, command.Execute())

	storage := filepath.Join(root, ".backlog")
	recordPath := filepath.Join(storage, config.ArtifactSchemaRecordFilename)
	require.FileExists(t, recordPath, "fresh init must persist the workspace schema requirement")

	require.NoError(t, os.Remove(recordPath))
	before := snapshotA18WorkspaceFiles(t, root)

	command = NewRootCommand()
	command.SetOut(new(bytes.Buffer))
	command.SetErr(new(bytes.Buffer))
	command.SetArgs([]string{"init", "--cwd", root})
	require.NoError(t, command.Execute())

	assert.NoFileExists(t, recordPath, "re-running init on a legacy config must not create a requirement")
	after := snapshotA18WorkspaceFiles(t, root)
	assert.Equal(t, before, after, "re-running init on a legacy workspace must change nothing")
}

func TestU223A18_InitAndInstallRetryRecordWriteFailure(t *testing.T) {
	for _, commandName := range []string{"init", "install"} {
		t.Run(commandName, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlog")
			storage := filepath.Join(root, ".backlog")
			configPath := filepath.Join(storage, "config.yaml")
			recordPath := filepath.Join(storage, config.ArtifactSchemaRecordFilename)

			originalHook := initBeforeWriteDefaultsHook
			t.Cleanup(func() { initBeforeWriteDefaultsHook = originalHook })
			var once sync.Once
			initBeforeWriteDefaultsHook = func() {
				once.Do(func() {
					require.NoError(t, os.Mkdir(recordPath, 0o755))
				})
			}

			command := NewRootCommand()
			command.SetOut(new(bytes.Buffer))
			command.SetErr(new(bytes.Buffer))
			command.SetArgs([]string{commandName, "--cwd", root})
			require.Error(t, command.Execute(), "the obstructed record write must fail")
			assert.NoFileExists(t, configPath, "config publication must wait for the requirement record")

			require.NoError(t, os.Remove(recordPath))
			defaults, _, err := config.RenderDefaultBootstrapFiles()
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(configPath, defaults["config.yaml"], 0o644))
			initBeforeWriteDefaultsHook = nil
			command = NewRootCommand()
			command.SetOut(new(bytes.Buffer))
			command.SetErr(new(bytes.Buffer))
			command.SetArgs([]string{commandName, "--cwd", root})
			require.NoError(t, command.Execute(), "the pending marker must make retry repair the record")
			assert.FileExists(t, configPath)
			assert.FileExists(t, recordPath)

			before := snapshotA18WorkspaceFiles(t, root)
			command = NewRootCommand()
			command.SetOut(new(bytes.Buffer))
			command.SetErr(new(bytes.Buffer))
			command.SetArgs([]string{commandName, "--cwd", root})
			require.NoError(t, command.Execute())
			assert.Equal(t, before, snapshotA18WorkspaceFiles(t, root), "retry after repair must be idempotent")
		})
	}
}

func TestU223A18_InitPreservesPreexistingRequirement(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlog")
	require.NoError(t, os.Mkdir(storage, 0o755))
	recordPath := filepath.Join(storage, config.ArtifactSchemaRecordFilename)
	custom := []byte("contract_format: \"1\"\nartifact_schema: 99\n")
	require.NoError(t, os.WriteFile(recordPath, custom, 0o600))

	command := NewRootCommand()
	command.SetOut(new(bytes.Buffer))
	command.SetErr(new(bytes.Buffer))
	command.SetArgs([]string{"init", "--cwd", root})
	require.NoError(t, command.Execute())

	after, err := os.ReadFile(recordPath)
	require.NoError(t, err)
	assert.Equal(t, custom, after, "bootstrap must never overwrite an existing requirement")
	assert.FileExists(t, filepath.Join(storage, "config.yaml"))
}

func TestU223A18_InitAndInstallRetryRejectsInvalidExistingRequirement(t *testing.T) {
	for _, commandName := range []string{"init", "install"} {
		t.Run(commandName, func(t *testing.T) {
			root := t.TempDir()
			storage := filepath.Join(root, ".backlog")
			require.NoError(t, os.Mkdir(storage, 0o755))
			invalid := []byte("not a requirement record\n")
			markerPath := filepath.Join(storage, config.ArtifactSchemaPublicationMarkerFilename)
			recordPath := filepath.Join(storage, config.ArtifactSchemaRecordFilename)
			require.NoError(t, os.WriteFile(markerPath, nil, 0o644))
			require.NoError(t, os.WriteFile(recordPath, invalid, 0o644))

			command := NewRootCommand()
			command.SetOut(new(bytes.Buffer))
			command.SetErr(new(bytes.Buffer))
			command.SetArgs([]string{commandName, "--cwd", root})
			require.Error(t, command.Execute())
			after, err := os.ReadFile(recordPath)
			require.NoError(t, err)
			assert.Equal(t, invalid, after, "retry must not accept or replace invalid existing bytes")
			assert.FileExists(t, markerPath, "failed repair must remain pending")
			assert.NoFileExists(t, filepath.Join(storage, "config.yaml"))
		})
	}
}

func TestU223A18_InitAfterCreateFailureOnlyCleansCreatedRecord(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlog")
	require.NoError(t, os.Mkdir(storage, 0o755))
	markerPath := filepath.Join(storage, config.ArtifactSchemaPublicationMarkerFilename)
	recordPath := filepath.Join(storage, config.ArtifactSchemaRecordFilename)
	replacement := []byte("preexisting replacement\n")
	require.NoError(t, os.WriteFile(markerPath, nil, 0o644))
	originalHook := exclusiveBootstrapCreateAfterCreateHook
	t.Cleanup(func() { exclusiveBootstrapCreateAfterCreateHook = originalHook })
	exclusiveBootstrapCreateAfterCreateHook = func(path string, file *os.File) error {
		if path != recordPath {
			return nil
		}
		require.NoError(t, file.Close())
		require.NoError(t, os.Remove(path))
		require.NoError(t, os.WriteFile(path, replacement, 0o600))
		return os.ErrInvalid
	}

	command := NewRootCommand()
	command.SetOut(new(bytes.Buffer))
	command.SetErr(new(bytes.Buffer))
	command.SetArgs([]string{"init", "--cwd", root})
	require.Error(t, command.Execute())
	after, err := os.ReadFile(recordPath)
	require.NoError(t, err)
	assert.Equal(t, replacement, after, "cleanup must not remove a replacement at the created path")
	assert.FileExists(t, markerPath)
	assert.NoFileExists(t, filepath.Join(storage, "config.yaml"))
}

func snapshotA18WorkspaceFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		relative, relativeErr := filepath.Rel(root, path)
		if relativeErr != nil {
			return relativeErr
		}
		files[filepath.ToSlash(relative)] = string(raw)
		return nil
	})
	require.NoError(t, err)
	return files
}
