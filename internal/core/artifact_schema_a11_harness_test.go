package core

import "testing"

func TestU223A11_AdoptAndBulkStatusPreflightArtifactSchemaScope(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		fileName string
		function string
	}{
		{name: "adopt", fileName: "shipment_lifecycle.go", function: "adoptItem"},
		{name: "bulk status", fileName: "queue.go", function: "BulkUpdateStatus"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			assertFunctionCalls(t, testCase.fileName, testCase.function, "preflightArtifactSchemaScope")
		})
	}
}
