package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/cli"
	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
)

func TestMigrateLayout_AuthorizationGatePreservesWorkspace(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "migrate", args: []string{"migrate"}},
		{name: "rollback", args: []string{"migrate", "--rollback"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root, _, _ := setupCLILayoutMigration(t, test.name == "rollback")
			t.Setenv("BACKLOGIT_ENABLE_LAYOUT_MIGRATION", "")
			before := snapshotTree(t, root)
			cmd, output := migrateLayoutCommand(root, test.args...)

			err := cmd.Execute()

			require.ErrorContains(t, err, "BACKLOGIT_ENABLE_LAYOUT_MIGRATION=1")
			require.Equal(t, before, snapshotTree(t, root))
			require.Contains(t, output.String(), "BACKLOGIT_ENABLE_LAYOUT_MIGRATION=1")
		})
	}
}

func TestMigrateLayout_LiveOperationsRequireAuthorization(t *testing.T) {
	t.Run("migrate", func(t *testing.T) {
		root, source, destination := setupCLILayoutMigration(t, false)
		t.Setenv("BACKLOGIT_ENABLE_LAYOUT_MIGRATION", "1")

		cmd, _ := migrateLayoutCommand(root, "migrate")
		require.NoError(t, cmd.Execute())

		require.NoFileExists(t, source)
		require.FileExists(t, destination)
	})

	t.Run("rollback", func(t *testing.T) {
		root, source, destination := setupCLILayoutMigration(t, true)
		t.Setenv("BACKLOGIT_ENABLE_LAYOUT_MIGRATION", "1")

		cmd, _ := migrateLayoutCommand(root, "migrate", "--rollback")
		require.NoError(t, cmd.Execute())

		require.FileExists(t, source)
		require.NoFileExists(t, destination)
	})
}

func TestMigrateLayout_DryRunDoesNotRequireAuthorization(t *testing.T) {
	root, source, destination := setupCLILayoutMigration(t, false)
	t.Setenv("BACKLOGIT_ENABLE_LAYOUT_MIGRATION", "")
	statePath := filepath.Join(root, ".backlogit", ".migration-state")
	before := mustReadMigrationFile(t, source)

	cmd, output := migrateLayoutCommand(root, "migrate", "--dry-run")
	require.NoError(t, cmd.Execute())

	require.Contains(t, output.String(), "would move")
	require.Equal(t, before, mustReadMigrationFile(t, source))
	require.FileExists(t, source)
	require.NoFileExists(t, destination)
	require.NoFileExists(t, statePath)
}

func TestMigrateLayout_RollbackDryRunAlwaysRefused(t *testing.T) {
	for _, enabled := range []string{"", "1"} {
		t.Run("enabled="+enabled, func(t *testing.T) {
			root, _, _ := setupCLILayoutMigration(t, true)
			t.Setenv("BACKLOGIT_ENABLE_LAYOUT_MIGRATION", enabled)
			before := snapshotTree(t, root)

			cmd, _ := migrateLayoutCommand(root, "migrate", "--rollback", "--dry-run")
			err := cmd.Execute()

			require.ErrorContains(t, err, "--rollback --dry-run")
			require.Equal(t, before, snapshotTree(t, root))
		})
	}
}

func setupCLILayoutMigration(t *testing.T, rolledForward bool) (root, source, destination string) {
	t.Helper()
	root = t.TempDir()
	storageRoot := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storageRoot, "tasks"), 0o755))
	require.NoError(t, config.WriteDefaults(storageRoot))
	source = filepath.Join(storageRoot, "tasks", "T001-cli-layout.md")
	artifact := []byte(`---
id: T001
artifact_type: task
artifact_schema: 1
status: queued
title: CLI layout migration
created_at: 2026-12-28T00:00:00Z
updated_at: 2026-12-28T00:00:00Z
---
`)
	require.NoError(t, os.WriteFile(source, artifact, 0o644))
	ws, err := core.NewWorkspace(context.Background(), root)
	require.NoError(t, err)
	require.NoError(t, ws.Close())
	destination = filepath.Join(storageRoot, "queue", filepath.Base(source))
	if rolledForward {
		require.NoError(t, os.MkdirAll(filepath.Dir(destination), 0o755))
		require.NoError(t, os.Rename(source, destination))
		statePath := filepath.Join(storageRoot, ".migration-state")
		require.NoError(t, os.WriteFile(statePath, []byte(
			`[{"from":`+strconv.Quote(source)+`,"to":`+strconv.Quote(destination)+`}]`,
		), 0o644))
	}
	return root, source, destination
}

func migrateLayoutCommand(root string, args ...string) (*cobra.Command, *bytes.Buffer) {
	cmd := cli.NewRootCommand()
	output := new(bytes.Buffer)
	cmd.SetOut(output)
	cmd.SetErr(output)
	cmd.SetArgs(append([]string{"--cwd", root}, args...))
	return cmd, output
}

func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	snapshot := make(map[string]string)
	require.NoError(t, filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			snapshot[relative+"/"] = ""
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		snapshot[relative] = string(data)
		return nil
	}))
	return snapshot
}

func mustReadMigrationFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}
