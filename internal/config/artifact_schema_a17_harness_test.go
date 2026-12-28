package config

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	blerrors "github.com/softwaresalt/backlogit/internal/errors"
)

func TestU223A17_WorkspaceSchemaRecordDeclarationShape(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "artifact_schema_record.go", nil, 0)
	if err != nil {
		t.Fatalf("workspace schema requirement record is not declared in artifact_schema_record.go: %v", err)
	}

	var hasRead, hasWrite, hasLenient bool
	ast.Inspect(file, func(node ast.Node) bool {
		fn, ok := node.(*ast.FuncDecl)
		if !ok {
			return true
		}
		name := strings.ToLower(fn.Name.Name)
		hasRead = hasRead || strings.Contains(name, "read") || strings.Contains(name, "load")
		hasWrite = hasWrite || strings.Contains(name, "write") || strings.Contains(name, "save")
		hasLenient = hasLenient || strings.Contains(name, "lenient")
		return true
	})
	if !hasRead {
		t.Error("artifact schema record read function is not declared")
	}
	if !hasWrite {
		t.Error("artifact schema record write function is not declared")
	}
	if !hasLenient {
		t.Error("artifact schema record lenient reader is not declared")
	}

	manifest, err := parser.ParseFile(fset, "../db/manifest.go", nil, 0)
	if err != nil {
		t.Fatalf("parse db manifest: %v", err)
	}
	foundRecord := false
	ast.Inspect(manifest, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if ok && literal.Kind == token.STRING && strings.Contains(literal.Value, "artifact-schema.yaml") {
			foundRecord = true
		}
		return true
	})
	if !foundRecord {
		t.Error("artifact-schema.yaml is not classified in db manifest")
	}
}

func TestU223A17_RequirementOpenIsAtomicAndNoFollow(t *testing.T) {
	t.Parallel()

	workspace := t.TempDir()
	recordPath := filepath.Join(workspace, ArtifactSchemaRecordFilename)
	require.NoError(t, os.WriteFile(
		recordPath,
		[]byte("contract_format: \"1\"\nartifact_schema: 1\n"),
		0o600,
	))

	_, found, err := readWorkspaceArtifactSchemaRecordUsingOpener(
		workspace,
		func(workspacePath, name string) (*os.File, error) {
			require.Equal(t, ArtifactSchemaRecordFilename, name)
			require.NoError(t, os.Rename(recordPath, recordPath+".replaced"))
			require.NoError(t, os.Mkdir(recordPath, 0o700))
			return openWorkspaceArtifactSchemaRecord(workspacePath, name)
		},
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrWorkspaceSchemaUnsupported)
	assert.False(t, found)
}

func TestU223A17_RejectsRedirectedAndNonRegularRequirementRecords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T, workspace, recordPath string)
	}{
		{
			name: "file symlink",
			setup: func(t *testing.T, workspace, recordPath string) {
				t.Helper()
				target := filepath.Join(workspace, "target.yaml")
				require.NoError(t, os.WriteFile(target, []byte("contract_format: \"1\"\nartifact_schema: 1\n"), 0o600))
				if err := os.Symlink(target, recordPath); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			},
		},
		{
			name: "dangling symlink",
			setup: func(t *testing.T, _, recordPath string) {
				t.Helper()
				if err := os.Symlink("missing-target.yaml", recordPath); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			},
		},
		{
			name: "directory",
			setup: func(t *testing.T, _, recordPath string) {
				t.Helper()
				require.NoError(t, os.Mkdir(recordPath, 0o700))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := t.TempDir()
			recordPath := filepath.Join(workspace, ArtifactSchemaRecordFilename)
			tt.setup(t, workspace, recordPath)

			_, err := ReadWorkspaceSchemaRequirementLenient(workspace)
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrWorkspaceSchemaUnsupported)
		})
	}
}

func TestU223A17_MissingRequirementDefaultsToOne(t *testing.T) {
	t.Parallel()

	record, err := ReadWorkspaceSchemaRequirementLenient(t.TempDir())
	require.NoError(t, err)
	assert.Equal(t, ArtifactSchemaRecord{
		ContractFormat: workspaceContractFormat,
		ArtifactSchema: 1,
	}, record)
}

func TestU223A17_ContractFormatRequiresStringYAMLTag(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		yaml string
	}{
		{
			name: "numeric scalar",
			yaml: "contract_format: 1\nartifact_schema: 1\n",
		},
		{
			name: "explicit integer tag",
			yaml: "contract_format: !!int \"1\"\nartifact_schema: 1\n",
		},
		{
			name: "fractional artifact schema",
			yaml: "contract_format: \"1\"\nartifact_schema: 1.9\n",
		},
		{
			name: "string artifact schema",
			yaml: "contract_format: \"1\"\nartifact_schema: \"1\"\n",
		},
		{
			name: "merge key with numeric contract format",
			yaml: "<<: {contract_format: 1}\nartifact_schema: 1\n",
		},
		{
			name: "duplicate field",
			yaml: "contract_format: \"1\"\ncontract_format: \"1\"\nartifact_schema: 1\n",
		},
		{
			name: "unknown field",
			yaml: "contract_format: \"1\"\nartifact_schema: 1\nunknown: true\n",
		},
		{
			name: "multiple documents",
			yaml: "contract_format: \"1\"\nartifact_schema: 1\n---\ncontract_format: \"1\"\nartifact_schema: 1\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := t.TempDir()
			require.NoError(t, os.WriteFile(
				filepath.Join(workspace, ArtifactSchemaRecordFilename),
				[]byte(tt.yaml),
				0o600,
			))

			_, err := ReadWorkspaceSchemaRequirementLenient(workspace)
			require.Error(t, err)
			assert.True(t, errors.Is(err, ErrWorkspaceSchemaUnsupported), err)
		})
	}
}

func TestU223A17_RejectsDuplicateBugLevelKeys(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(workspace, "config.yaml"),
		[]byte("bug_level: 3\nbug_level: 3-schema2\n"),
		0o600,
	))

	_, err := ReadArtifactSchemaRecordLenient(workspace)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrWorkspaceSchemaUnsupported), err)
}

func TestU223A17_EncodedRequirementReaderRejectsBypassValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		config string
	}{
		{
			name:   "YAML merge key",
			config: "<<: {bug_level: 3-schema2}\n",
		},
		{
			name:   "unsupported encoded level",
			config: "bug_level: 4-schema1\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			workspace := t.TempDir()
			require.NoError(t, os.WriteFile(
				filepath.Join(workspace, "config.yaml"),
				[]byte(tt.config),
				0o600,
			))

			_, err := ReadArtifactSchemaRecordLenient(workspace)
			require.Error(t, err)
			assert.ErrorIs(t, err, blerrors.ErrValidation)
		})
	}
}
