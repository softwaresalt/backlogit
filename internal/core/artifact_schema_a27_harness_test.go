package core

import "testing"

func TestU223A27_ShipmentLifecycleMutationsPreflightArtifactSchemaScope(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		function string
	}{
		{name: "add", function: "AddItemToShipment"},
		{name: "block", function: "BlockShipment"},
		{name: "unblock", function: "UnblockShipment"},
		{name: "return", function: "ReturnBlockedItem"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			assertFunctionCalls(t, "shipment.go", testCase.function, "preflightArtifactSchemaScope")
		})
	}
}
