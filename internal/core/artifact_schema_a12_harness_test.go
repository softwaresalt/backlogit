package core

import "testing"

func TestU223A12_ReconstituteAndCustodyPreflightArtifactSchemaScope(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		fileName string
		function string
	}{
		{name: "reconstitute", fileName: "shipment_reconstitute.go", function: "ReconstituteShipments"},
		{name: "custody offer", fileName: "custody_exec.go", function: "OfferCustodyHandoff"},
		{name: "custody accept", fileName: "custody_exec.go", function: "AcceptCustodyHandoff"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			assertFunctionCalls(t, testCase.fileName, testCase.function, "preflightArtifactSchemaScope")
		})
	}
}
