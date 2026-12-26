package core

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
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

func TestU223A10_ManifestMutationsHoldExplicitScopeThroughJournal(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		run      func(*testing.T, *u1Fixture) error
		artifact func(*u1Fixture) []string
		observer func(*u1Fixture) string
	}{
		{
			name: "remove",
			run: func(t *testing.T, fx *u1Fixture) error {
				_, err := RemoveFromShipment(fx.ctx, fx.ws, fx.shipA.ID, fx.task1.ID, ShipmentManifestOptions{})
				return err
			},
			artifact: func(fx *u1Fixture) []string {
				return append([]string{fx.shipA.ID}, fx.feat.ID, fx.task1.ID, fx.task2.ID)
			},
			observer: func(fx *u1Fixture) string { return fx.task2.ID },
		},
		{
			name: "move",
			run: func(t *testing.T, fx *u1Fixture) error {
				_, err := MoveShipmentItem(
					fx.ctx,
					fx.ws,
					fx.task1.ID,
					fx.shipA.ID,
					fx.shipB.ID,
					ShipmentManifestOptions{},
				)
				return err
			},
			artifact: func(fx *u1Fixture) []string {
				return []string{
					fx.shipA.ID, fx.shipB.ID,
					fx.feat.ID, fx.feat2.ID,
					fx.task1.ID, fx.task2.ID, fx.task3.ID,
				}
			},
			observer: func(fx *u1Fixture) string { return fx.task2.ID },
		},
		{
			name: "reorder",
			run: func(t *testing.T, fx *u1Fixture) error {
				_, err := ReorderShipment(fx.ctx, fx.ws, fx.shipA.ID, ShipmentManifestOptions{Auto: true})
				return err
			},
			artifact: func(fx *u1Fixture) []string {
				return append([]string{fx.shipA.ID}, fx.feat.ID, fx.task1.ID, fx.task2.ID)
			},
			observer: func(fx *u1Fixture) string { return fx.task2.ID },
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			fx := newU1Fixture(t)
			expected := uniqueNonEmptyStrings(testCase.artifact(fx))
			sort.Strings(expected)
			observerID := testCase.observer(fx)

			var acquired []string
			previousLockHook := artifactMutationLockBarrierHook
			artifactMutationLockBarrierHook = func(lockedID string) {
				acquired = append(acquired, lockedID)
			}
			previousPreflightHook := artifactSchemaPreflightBarrierHook
			observerErr := error(nil)
			preflightObserved := false
			artifactSchemaPreflightBarrierHook = func() {
				preflightObserved = true
				artifactMutationLockBarrierHook = nil
				unlock, err := lockArtifactMutation(fx.ctx, fx.ws, observerID)
				observerErr = err
				if unlock != nil {
					require.NoError(t, unlock())
				}
				artifactMutationLockBarrierHook = previousLockHook
			}
			t.Cleanup(func() {
				artifactMutationLockBarrierHook = previousLockHook
				artifactSchemaPreflightBarrierHook = previousPreflightHook
			})

			require.NoError(t, testCase.run(t, fx))
			require.True(t, preflightObserved, "operation never reached the post-preflight barrier")
			assert.Equal(t, expected, acquired[:min(len(acquired), len(expected))],
				"artifact locks must be acquired in sorted explicit-scope order")
			assert.ErrorIs(t, observerErr, ErrTaskBusy,
				"unrelated manifest member %s must remain locked through preflight and journal", observerID)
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
