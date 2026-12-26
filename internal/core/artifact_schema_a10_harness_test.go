package core

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestU223A10_ManifestMutationsPreflightArtifactSchemaScope(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		fileName string
		function string
	}{
		{name: "remove", fileName: "shipment_ops.go", function: "RemoveFromShipment"},
		{name: "move", fileName: "shipment_ops.go", function: "MoveShipmentItem"},
		{name: "reorder", fileName: "shipment_manifest.go", function: "ReorderShipment"},
		{name: "dispose", fileName: "shipment_disposition.go", function: "DisposeQueuedShipment"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			assertFunctionCalls(t, testCase.fileName, testCase.function, "preflightArtifactSchemaScope")
		})
	}
}

func assertFunctionCalls(t *testing.T, fileName, functionName, calleeName string) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), fileName, nil, 0)
	require.NoError(t, err, "%s must parse", fileName)

	var function *ast.FuncDecl
	ast.Inspect(file, func(node ast.Node) bool {
		declaration, ok := node.(*ast.FuncDecl)
		if ok && declaration.Name.Name == functionName {
			function = declaration
		}
		return function == nil
	})
	require.NotNil(t, function, "func %s must be declared in %s", functionName, fileName)

	found := false
	ast.Inspect(function.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		identifier, ok := call.Fun.(*ast.Ident)
		found = found || (ok && identifier.Name == calleeName)
		return !found
	})
	assert.True(t, found, "%s must call %s before its first write", functionName, calleeName)
}
