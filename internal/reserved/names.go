// Package reserved centralizes names reserved for backlog artifact metadata.
package reserved

import "strings"

// ArtifactSchemaName is the frontmatter key reserved for artifact schema metadata.
const ArtifactSchemaName = "artifact_schema"

// EqualFold reports whether left and right are equal under Unicode simple case
// folding. It is locale-independent and equivalent to strings.EqualFold.
func EqualFold(left, right string) bool {
	return strings.EqualFold(left, right)
}

// IsArtifactSchemaName reports whether name is the reserved artifact_schema
// name under Unicode simple case folding.
func IsArtifactSchemaName(name string) bool {
	return EqualFold(name, ArtifactSchemaName)
}
