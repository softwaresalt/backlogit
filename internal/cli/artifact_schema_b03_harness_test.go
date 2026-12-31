package cli

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/models"
	"github.com/softwaresalt/backlogit/internal/version"
)

func TestU224A03_ContractBuilderDeclaration(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join("..", "schemacontract", "show.go"), nil, 0)
	if !assert.NoError(t, err, "contract builder is not declared in internal/schemacontract/show.go") {
		return
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv == nil && fn.Name.IsExported() && fn.Name.Name == "BuildContract" {
			assert.NotNil(t, fn.Type.Results, "builder must return a contract")
			return
		}
	}
	t.Error("BuildContract is not declared in internal/schemacontract/show.go")
}

func TestU224A03_SchemaShowReportsV1ContractReadOnly(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(storage, 0o755))
	require.NoError(t, config.WriteDefaults(storage))
	require.NoError(t, os.WriteFile(filepath.Join(storage, config.ArtifactSchemaRecordFilename), []byte("contract_format: \"1\"\nartifact_schema: 99\n"), 0o600))
	before := snapshotB03Files(t, root)

	cmd := NewRootCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"schema", "show", "--format", "json", "--cwd", root})
	err := cmd.Execute()
	if !assert.NoError(t, err, "schema show must work on a newer workspace without opening it for mutation") {
		return
	}

	var got map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(out.Bytes(), &got), "schema show must emit a single JSON object: %s", out.String())
	assert.JSONEq(t, `"1"`, string(got["contract_format"]))
	assert.JSONEq(t, `"backlogit"`, string(got["tool"]))
	assert.JSONEq(t, `"`+version.Resolve()+`"`, string(got["tool_version"]))
	var contracts map[string]map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(got["contracts"], &contracts))
	require.Contains(t, contracts, "artifact-schema")
	contract := contracts["artifact-schema"]
	assert.JSONEq(t, `["1"]`, string(contract["reads"]), "the current binary supports only schema 1")
	assert.JSONEq(t, `["1"]`, string(contract["writes"]), "the current binary writes only schema 1")
	assert.JSONEq(t, `"99"`, string(contract["workspace"]), "the newer workspace must be reported, not refused")
	assert.Equal(t, 1, models.SupportedArtifactSchema)
	assert.Equal(t, before, snapshotB03Files(t, root), "schema show must not write any file")
}

func TestU224A03_SchemaShowLegacyWorkspaceDefaultsToOne(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(storage, 0o755))
	require.NoError(t, config.WriteDefaults(storage))
	before := snapshotB03Files(t, root)

	cmd := NewRootCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"schema", "show", "--format", "json", "--cwd", root})
	err := cmd.Execute()
	if !assert.NoError(t, err, "schema show is not registered on the root command") {
		return
	}
	var got struct {
		Contracts map[string]struct {
			Workspace string `json:"workspace"`
		} `json:"contracts"`
	}
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	assert.Equal(t, "1", got.Contracts["artifact-schema"].Workspace)
	assert.Equal(t, before, snapshotB03Files(t, root))
}

func snapshotB03Files(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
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
		files[filepath.ToSlash(relative)] = string(data)
		return nil
	})
	require.NoError(t, err)
	return files
}
