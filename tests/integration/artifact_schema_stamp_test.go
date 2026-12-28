package integration_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core"
	"github.com/softwaresalt/backlogit/internal/db"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A23_EveryWritePathUsesTheStampGuard(t *testing.T) {
	tests := []struct {
		name      string
		file      string
		functions []string
		callee    string
	}{
		{
			name:      "archive and unarchive",
			file:      "internal/core/archive.go",
			functions: []string{"ArchiveItem", "unarchiveItem"},
			callee:    "stampArtifactSchema",
		},
		{
			name:      "archive reconciliation",
			file:      "internal/core/archive_reconcile.go",
			functions: []string{"setItemStatusAndMeta"},
			callee:    "stampArtifactSchema",
		},
		{
			name:      "shipment reconciliation",
			file:      "internal/core/shipment_reconcile_transaction.go",
			functions: []string{"shipmentReconcileBuildArchiveContent"},
			callee:    "stampArtifactSchema",
		},
		{
			name:      "typed size and complexity writers",
			file:      "internal/core/artifact_size.go",
			functions: []string{"SetArtifactSizeWithProvenance"},
			callee:    "stampArtifactSchema",
		},
		{
			name:      "complexity writer",
			file:      "internal/core/artifact_complexity.go",
			functions: []string{"SetArtifactComplexityWithProvenance"},
			callee:    "stampArtifactSchema",
		},
		{
			name:      "doctor repair writers",
			file:      "internal/core/doctor.go",
			functions: []string{"rewriteArchivedFromField", "removeArchivedFromField"},
			callee:    "stampArtifactSchema",
		},
		{
			name:      "section writer",
			file:      "internal/core/artifact_section_write.go",
			functions: []string{"WriteArtifactSections"},
			callee:    "stampArtifactSchema",
		},
		{
			name:      "governed rebuild writer",
			file:      "internal/core/artifacts.go",
			functions: []string{"validateGovernedArtifactSchemaRewrite"},
			callee:    "ValidateArtifactSchemaRewrite",
		},
		{
			name:      "claim and ship lifecycle",
			file:      "internal/core/shipment_lifecycle.go",
			functions: []string{"ClaimShipment", "ShipShipment", "adoptItem"},
			callee:    "preflightArtifactSchemaScope",
		},
		{
			name:      "block unblock and add lifecycle",
			file:      "internal/core/shipment.go",
			functions: []string{"BlockShipment", "UnblockShipment", "AddItemToShipment"},
			callee:    "preflightArtifactSchemaScope",
		},
		{
			name:      "shipment return",
			file:      "internal/core/shipment.go",
			functions: []string{"ReturnBlockedItem"},
			callee:    "preflightArtifactSchemaScope",
		},
		{
			name:      "manifest mutations",
			file:      "internal/core/shipment_ops.go",
			functions: []string{"RemoveFromShipment", "MoveShipmentItem"},
			callee:    "preflightArtifactSchemaScope",
		},
		{
			name:      "manifest reorder",
			file:      "internal/core/shipment_manifest.go",
			functions: []string{"ReorderShipment"},
			callee:    "preflightArtifactSchemaScope",
		},
		{
			name:      "shipment disposition",
			file:      "internal/core/shipment_disposition.go",
			functions: []string{"DisposeQueuedShipment"},
			callee:    "preflightArtifactSchemaScope",
		},
		{
			name:      "bulk status",
			file:      "internal/core/queue.go",
			functions: []string{"BulkUpdateStatus"},
			callee:    "preflightArtifactSchemaScope",
		},
		{
			name:      "reconstitute",
			file:      "internal/core/shipment_reconstitute.go",
			functions: []string{"ReconstituteShipments"},
			callee:    "preflightArtifactSchemaScope",
		},
		{
			name:      "custody",
			file:      "internal/core/custody_exec.go",
			functions: []string{"OfferCustodyHandoff", "AcceptCustodyHandoff"},
			callee:    "preflightArtifactSchemaScope",
		},
		{
			name:      "recovery entry points",
			file:      "internal/core/shipment_recovery.go",
			functions: []string{"NormalizeBlockedShipment", "NormalizeBlockedShipmentForRecovery", "normalizeBlockedShipment"},
			callee:    "preflightArtifactSchemaScope",
		},
		{
			name:      "relocation",
			file:      "internal/core/relocate.go",
			functions: []string{"RelocateArtifactFile"},
			callee:    "preflightArtifactSchemaScope",
		},
		{
			name:      "delete",
			file:      "internal/core/delete_crashsafe_042.go",
			functions: []string{"DeleteArtifact"},
			callee:    "preflightArtifactSchemaScope",
		},
	}

	require.NotEmpty(t, tests, "write-path matrix must not be vacuous")
	repositoryRoot := filepath.Clean(filepath.Join("..", ".."))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source, err := parser.ParseFile(
				token.NewFileSet(),
				filepath.Join(repositoryRoot, tt.file),
				nil,
				0,
			)
			require.NoError(t, err, "parse %s", tt.file)

			for _, function := range tt.functions {
				assert.True(t, functionCalls(source, function, tt.callee),
					"%s must call %s", function, tt.callee)
			}
		})
	}
}

func TestU223A23_WriteSurvivalStampsEveryArtifactType(t *testing.T) {
	root := setupIntegrationWorkspace(t)
	ws, err := core.NewWorkspace(t.Context(), root)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ws.Close()) })

	feature, err := core.CreateArtifact(t.Context(), ws, "stamp feature", "feature")
	require.NoError(t, err)
	artifactTypes := []struct {
		name     string
		artifact *models.Artifact
	}{
		{name: "feature", artifact: feature},
	}

	for _, artifactType := range []struct {
		name string
		opts []core.Option
	}{
		{name: "task", opts: []core.Option{core.WithParent(feature.ID)}},
		{name: "deliberation"},
	} {
		artifact, createErr := core.CreateArtifact(
			t.Context(),
			ws,
			"stamp "+artifactType.name,
			artifactType.name,
			artifactType.opts...,
		)
		require.NoError(t, createErr)
		artifactTypes = append(artifactTypes, struct {
			name     string
			artifact *models.Artifact
		}{name: artifactType.name, artifact: artifact})
	}
	bugParent, err := core.CreateArtifact(
		t.Context(), ws, "stamp bug parent", "task", core.WithParent(feature.ID),
	)
	require.NoError(t, err)
	bug, err := core.CreateArtifact(
		t.Context(), ws, "stamp bug", "bug", core.WithParent(bugParent.ID),
	)
	require.NoError(t, err)
	artifactTypes = append(artifactTypes, struct {
		name     string
		artifact *models.Artifact
	}{name: "bug", artifact: bug})

	shipment, err := core.CreateShipment(t.Context(), ws, "stamp shipment", nil)
	require.NoError(t, err)
	artifactTypes = append(artifactTypes, struct {
		name     string
		artifact *models.Artifact
	}{name: "shipment", artifact: shipment})

	for _, tt := range artifactTypes {
		path, findErr := core.FindArtifactPath(t.Context(), ws, tt.artifact.ID)
		require.NoError(t, findErr)
		assertArtifactStamp(t, path, 1, tt.name)
	}

	for _, tt := range []struct {
		name     string
		artifact string
		run      func(*testing.T, *core.Workspace, string)
	}{
		{
			name: "governed update",
			run: func(t *testing.T, ws *core.Workspace, id string) {
				_, updateErr := core.UpdateArtifact(t.Context(), ws, id, map[string]any{"title": "updated"})
				require.NoError(t, updateErr)
			},
		},
		{
			name: "section update",
			run: func(t *testing.T, ws *core.Workspace, id string) {
				_, writeErr := core.WriteArtifactSections(t.Context(), ws, id, map[string]string{"description": "changed"})
				require.NoError(t, writeErr)
			},
		},
		{
			name:     "size update",
			artifact: "task",
			run: func(t *testing.T, ws *core.Workspace, id string) {
				_, sizeErr := core.SetArtifactSize(t.Context(), ws, id, "M")
				require.NoError(t, sizeErr)
			},
		},
		{
			name:     "complexity update",
			artifact: "task",
			run: func(t *testing.T, ws *core.Workspace, id string) {
				_, complexityErr := core.SetArtifactComplexity(t.Context(), ws, id, "medium")
				require.NoError(t, complexityErr)
			},
		},
		{
			name: "bulk status update",
			run: func(t *testing.T, ws *core.Workspace, id string) {
				result, bulkErr := core.BulkUpdateStatus(t.Context(), ws.DB, ws, []string{id}, "active")
				require.NoError(t, bulkErr)
				require.Equal(t, 1, result.Succeeded)
			},
		},
		{
			name: "archive",
			run: func(t *testing.T, ws *core.Workspace, id string) {
				_, archiveErr := core.ArchiveItem(t.Context(), ws.DB, ws, id)
				require.NoError(t, archiveErr)
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			matrixRoot := setupIntegrationWorkspace(t)
			matrixWS, openErr := core.NewWorkspace(t.Context(), matrixRoot)
			require.NoError(t, openErr)
			t.Cleanup(func() { require.NoError(t, matrixWS.Close()) })

			artifactType := tt.artifact
			var parentOption []core.Option
			if artifactType == "" {
				artifactType = "feature"
			} else {
				parent, parentErr := core.CreateArtifact(t.Context(), matrixWS, "matrix parent", "feature")
				require.NoError(t, parentErr)
				parentOption = []core.Option{core.WithParent(parent.ID)}
			}
			artifact, createErr := core.CreateArtifact(
				t.Context(),
				matrixWS,
				"matrix writer",
				artifactType,
				parentOption...,
			)
			require.NoError(t, createErr)
			path, findErr := core.FindArtifactPath(t.Context(), matrixWS, artifact.ID)
			require.NoError(t, findErr)
			removeArtifactStamp(t, path)
			_, rehydrateErr := db.Rehydrate(
				t.Context(),
				core.WorkspaceStorageRoot(matrixWS.RootPath),
				matrixWS.DB,
			)
			require.NoError(t, rehydrateErr)

			tt.run(t, matrixWS, artifact.ID)
			writtenPath, findErr := core.FindArtifactPath(t.Context(), matrixWS, artifact.ID)
			require.NoError(t, findErr)
			assertArtifactStamp(t, writtenPath, 1, tt.name)
		})
	}
}

func TestU223A23_NewerRecordIsIndexedAndNeverRewritten(t *testing.T) {
	root := setupIntegrationWorkspace(t)
	storageRoot := core.WorkspaceStorageRoot(root)
	path := filepath.Join(storageRoot, "queue", "923.001-T.md")
	original := models.SerializeFrontmatter(map[string]any{
		"id":              "923.001-T",
		"title":           "future layout",
		"status":          "queued",
		"priority":        "medium",
		"artifact_type":   "task",
		"artifact_schema": models.SupportedArtifactSchema + 1,
	}, "body")
	require.NoError(t, os.WriteFile(path, []byte(original), 0o644))

	ws, err := core.NewWorkspace(t.Context(), root)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ws.Close()) })
	indexedCount, err := db.Rehydrate(t.Context(), storageRoot, ws.DB)
	require.NoError(t, err)
	require.Equal(t, 1, indexedCount, "newer records must remain indexable")
	indexed, err := db.GetItem(t.Context(), ws.DB, "923.001-T")
	require.NoError(t, err)
	assert.Equal(t, models.SupportedArtifactSchema+1, indexed.ArtifactSchema)
	assert.True(t, indexed.ArtifactSchemaUnsupported)

	for _, tt := range []struct {
		name string
		run  func(*testing.T, *core.Workspace) error
	}{
		{
			name: "governed update",
			run: func(_ *testing.T, ws *core.Workspace) error {
				_, updateErr := core.UpdateArtifact(
					t.Context(), ws, "923.001-T", map[string]any{"title": "must fail"},
				)
				return updateErr
			},
		},
		{
			name: "section update",
			run: func(_ *testing.T, ws *core.Workspace) error {
				_, writeErr := core.WriteArtifactSections(
					t.Context(), ws, "923.001-T", map[string]string{"description": "must fail"},
				)
				return writeErr
			},
		},
		{
			name: "size update",
			run: func(_ *testing.T, ws *core.Workspace) error {
				_, sizeErr := core.SetArtifactSize(t.Context(), ws, "923.001-T", "M")
				return sizeErr
			},
		},
		{
			name: "complexity update",
			run: func(_ *testing.T, ws *core.Workspace) error {
				_, complexityErr := core.SetArtifactComplexity(
					t.Context(), ws, "923.001-T", "medium",
				)
				return complexityErr
			},
		},
		{
			name: "bulk status update",
			run: func(_ *testing.T, ws *core.Workspace) error {
				_, bulkErr := core.BulkUpdateStatus(
					t.Context(), ws.DB, ws, []string{"923.001-T"}, "active",
				)
				return bulkErr
			},
		},
		{
			name: "archive",
			run: func(_ *testing.T, ws *core.Workspace) error {
				_, archiveErr := core.ArchiveItem(t.Context(), ws.DB, ws, "923.001-T")
				return archiveErr
			},
		},
		{
			name: "delete",
			run: func(_ *testing.T, ws *core.Workspace) error {
				return core.DeleteArtifact(t.Context(), ws, "923.001-T")
			},
		},
		{
			name: "relocation",
			run: func(_ *testing.T, ws *core.Workspace) error {
				_, relocateErr := core.RelocateArtifactFile(
					t.Context(), ws, "task", "923.001-T", "active",
				)
				return relocateErr
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			writeErr := tt.run(t, ws)
			require.ErrorIs(t, writeErr, blerrors.ErrArtifactSchemaUnsupported)
			after, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.Equal(t, original, string(after), "refusal must preserve future record bytes")
		})
	}
}

func functionCalls(file *ast.File, functionName, callee string) bool {
	var body *ast.BlockStmt
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Name.Name == functionName {
			body = function.Body
			break
		}
	}
	if body == nil {
		return false
	}

	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		switch call := node.(type) {
		case *ast.CallExpr:
			switch function := call.Fun.(type) {
			case *ast.Ident:
				found = found || function.Name == callee
			case *ast.SelectorExpr:
				found = found || function.Sel.Name == callee
			}
		}
		return !found
	})
	return found
}

func assertArtifactStamp(t *testing.T, path string, want int, writer string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	frontmatter, _, err := models.ParseFrontmatter(string(raw))
	require.NoError(t, err)
	assert.Equal(t, want, frontmatter["artifact_schema"], "%s must stamp the artifact", writer)
}

func removeArtifactStamp(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	frontmatter, body, err := models.ParseFrontmatter(string(raw))
	require.NoError(t, err)
	delete(frontmatter, "artifact_schema")
	require.NoError(t, os.WriteFile(
		path,
		[]byte(models.SerializeFrontmatter(frontmatter, body)),
		0o644,
	))
}
