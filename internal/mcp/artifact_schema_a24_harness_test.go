package mcp

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestU223A24_SectionSurfacesRouteThroughCoreRewrite(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{name: "CLI", path: "../cli/update.go"},
		{name: "MCP", path: "tools.go"},
		{name: "templates", path: "../core/templates/service.go"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), tt.path, nil, 0)
			if !assert.NoError(t, err, "parse %s", tt.path) {
				return
			}

			routesThroughCore := false
			ast.Inspect(file, func(node ast.Node) bool {
				selector, ok := node.(*ast.SelectorExpr)
				if ok && selector.Sel.Name == "WriteArtifactSections" {
					routesThroughCore = true
				}
				return true
			})
			assert.True(t, routesThroughCore,
				"%s section writes must use core.WriteArtifactSections so stamp and refusal semantics are identical", tt.name)
		})
	}
}
