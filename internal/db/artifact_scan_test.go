package db

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/softwaresalt/backlogit/internal/config"
)

func TestU224A01_ClassifyArtifactFileBoundaries(t *testing.T) {
	registry := &config.RegistryConfig{Directories: []config.DirectoryRule{
		{Path: "routed/nested"},
		{Path: "archive/overlap"},
		{Path: "templates"},
	}}
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"queue/001-T.md", true},
		{"queue/nested/001-T.md", true},
		{"archive/001-T.md", true},
		{"routed/nested/deeper/001-T.md", true},
		{"routed/nestedness/001-T.md", false},
		{"routed/001-T.md", false},
		{"queue/README.txt", false},
		{"queue/.stash.md", false},
		{"templates/task.md", false},
		{"reconcile/report.md", false},
		{"reports/report.md", false},
		{"queue/templates/task.md", false},
		{"queue/../outside.md", false},
		{"../queue/001-T.md", false},
		{"001-T.md", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			assert.Equal(t, tc.want, ClassifyArtifactFile(filepath.FromSlash(tc.path), registry))
		})
	}
	assert.True(t, ClassifyArtifactFile("queue/001-T.md", nil))
	assert.True(t, ClassifyArtifactFile("archive/001-T.md", nil))
	assert.False(t, ClassifyArtifactFile("routed/nested/001-T.md", nil))
}
