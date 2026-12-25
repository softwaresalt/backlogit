package cli

import (
	"bytes"
	"os"
	"path/filepath"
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
