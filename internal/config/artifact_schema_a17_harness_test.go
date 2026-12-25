package config

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestU223A17_WorkspaceSchemaRecordDeclarationShape(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "artifact_schema_record.go", nil, 0)
	if err != nil {
		t.Fatalf("workspace schema requirement record is not declared in artifact_schema_record.go: %v", err)
	}

	var hasRead, hasWrite, hasLenient bool
	ast.Inspect(file, func(node ast.Node) bool {
		fn, ok := node.(*ast.FuncDecl)
		if !ok {
			return true
		}
		name := strings.ToLower(fn.Name.Name)
		hasRead = hasRead || strings.Contains(name, "read") || strings.Contains(name, "load")
		hasWrite = hasWrite || strings.Contains(name, "write") || strings.Contains(name, "save")
		hasLenient = hasLenient || strings.Contains(name, "lenient")
		return true
	})
	if !hasRead {
		t.Error("artifact schema record read function is not declared")
	}
	if !hasWrite {
		t.Error("artifact schema record write function is not declared")
	}
	if !hasLenient {
		t.Error("artifact schema record lenient reader is not declared")
	}

	manifest, err := parser.ParseFile(fset, "../db/manifest.go", nil, 0)
	if err != nil {
		t.Fatalf("parse db manifest: %v", err)
	}
	foundRecord := false
	ast.Inspect(manifest, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if ok && literal.Kind == token.STRING && strings.Contains(literal.Value, "artifact-schema.yaml") {
			foundRecord = true
		}
		return true
	})
	if !foundRecord {
		t.Error("artifact-schema.yaml is not classified in db manifest")
	}
}
