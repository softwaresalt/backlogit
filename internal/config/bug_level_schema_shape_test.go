package config

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestU223A19_BugLevelEncodingDeclarationShape(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "schema.go", nil, 0)
	if err != nil {
		t.Fatalf("parse schema.go: %v", err)
	}

	workspaceConfig := bugLevelShapeTypeSpec(file, "WorkspaceConfig")
	if workspaceConfig == nil {
		t.Fatal("WorkspaceConfig struct is not declared in schema.go")
	}
	structType, ok := workspaceConfig.Type.(*ast.StructType)
	if !ok {
		t.Fatal("WorkspaceConfig is not a struct")
	}

	for _, want := range []struct {
		name string
		typ  string
		tag  string
	}{
		{"BugLevel", "int", `yaml:"bug_level,omitempty" validate:"omitempty,oneof=2 3"`},
		{"ArtifactSchema", "int", `yaml:"-"`},
	} {
		field, found := bugLevelShapeStructField(structType, want.name)
		if !found {
			t.Errorf("WorkspaceConfig.%s is not declared in schema.go", want.name)
			continue
		}
		if bugLevelShapeExpr(field.Type) != want.typ {
			t.Errorf("WorkspaceConfig.%s type = %s, want %s", want.name, bugLevelShapeExpr(field.Type), want.typ)
		}
		gotTag := ""
		if field.Tag != nil {
			gotTag = strings.Trim(field.Tag.Value, "`")
		}
		if gotTag != want.tag {
			t.Errorf("WorkspaceConfig.%s tag = %q, want %q", want.name, gotTag, want.tag)
		}
	}

	if !bugLevelShapeHasUnmarshalReceiver(file) {
		t.Error("custom bug_level type does not declare UnmarshalYAML in schema.go")
	}
}

func bugLevelShapeTypeSpec(file *ast.File, name string) *ast.TypeSpec {
	for _, declaration := range file.Decls {
		gen, ok := declaration.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if ok && typeSpec.Name.Name == name {
				return typeSpec
			}
		}
	}
	return nil
}

func bugLevelShapeStructField(structType *ast.StructType, name string) (*ast.Field, bool) {
	for _, field := range structType.Fields.List {
		for _, candidate := range field.Names {
			if candidate.Name == name {
				return field, true
			}
		}
	}
	return nil, false
}

func bugLevelShapeExpr(expr ast.Expr) string {
	ident, ok := expr.(*ast.Ident)
	if !ok {
		return "?"
	}
	return ident.Name
}

func bugLevelShapeHasUnmarshalReceiver(file *ast.File) bool {
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Recv != nil && function.Name.Name == "UnmarshalYAML" {
			return true
		}
	}
	return false
}
