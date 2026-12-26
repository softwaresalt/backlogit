package core

import "testing"

func TestU223A28_RecoveryEntryPointsPreflightArtifactSchemaScope(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		fileName string
		function string
	}{
		{name: "pending operations", fileName: "shipment.go", function: "recoverPendingShipmentOperations"},
		{name: "blocked normalization", fileName: "shipment_recovery.go", function: "normalizeBlockedShipment"},
		{name: "recovery normalization", fileName: "shipment_recovery.go", function: "NormalizeBlockedShipmentForRecovery"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			assertFunctionCalls(t, testCase.fileName, testCase.function, "preflightArtifactSchemaScope")
		})
	}
}
