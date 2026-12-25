package core

import (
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
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A09_ClaimPreflightsNewerMemberBeforeJournal(t *testing.T) {
	preflightFile, parseErr := parser.ParseFile(
		token.NewFileSet(),
		"artifact_schema_preflight.go",
		nil,
		0,
	)
	if assert.NoError(t, parseErr,
		"artifact schema preflight helper is declared in artifact_schema_preflight.go") {
		hasHelper := false
		ast.Inspect(preflightFile, func(node ast.Node) bool {
			declaration, ok := node.(*ast.FuncDecl)
			if !ok {
				return true
			}
			name := strings.ToLower(declaration.Name.Name)
			hasHelper = hasHelper || (strings.Contains(name, "preflight") &&
				strings.Contains(name, "artifact") &&
				strings.Contains(name, "schema"))
			return true
		})
		assert.True(t, hasHelper, "artifact schema preflight helper must be declared")
	}

	ws := setupShipmentWorkspace(t)
	member, err := CreateArtifact(t.Context(), ws, "newer claim member", "feature")
	require.NoError(t, err)
	shipment, err := CreateShipment(t.Context(), ws, "newer member shipment", []string{member.ID})
	require.NoError(t, err)

	memberPath, err := FindArtifactPath(t.Context(), ws, member.ID)
	require.NoError(t, err)
	raw, err := os.ReadFile(memberPath)
	require.NoError(t, err)
	frontmatter, body, err := models.ParseFrontmatter(string(raw))
	require.NoError(t, err)
	frontmatter["artifact_schema"] = 2
	newer := models.SerializeFrontmatter(frontmatter, body)
	require.NoError(t, os.WriteFile(memberPath, []byte(newer), 0o644))

	shipmentPath, err := FindArtifactPath(t.Context(), ws, shipment.ID)
	require.NoError(t, err)
	shipmentBefore, err := os.ReadFile(shipmentPath)
	require.NoError(t, err)

	_, claimErr := ClaimShipment(t.Context(), ws, shipment.ID)
	assert.ErrorIs(t, claimErr, blerrors.ErrArtifactSchemaUnsupported)

	memberAfter, readErr := os.ReadFile(memberPath)
	require.NoError(t, readErr)
	assert.Equal(t, newer, string(memberAfter), "refused claim must preserve the newer member byte-for-byte")
	shipmentAfter, readErr := os.ReadFile(shipmentPath)
	require.NoError(t, readErr)
	assert.Equal(t, shipmentBefore, shipmentAfter, "refused claim must preserve the shipment byte-for-byte")

	journals, globErr := filepath.Glob(filepath.Join(
		WorkspaceStorageRoot(ws.RootPath),
		"ops",
		"shipment-operation-*.json",
	))
	require.NoError(t, globErr)
	assert.Empty(t, journals, "refused claim must not persist a lifecycle journal")
}
