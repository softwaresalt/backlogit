package models

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestU223A02_ArtifactSchemaDeclarationShape(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "artifact.go", nil, 0)
	if err != nil {
		t.Fatalf("parse artifact.go: %v", err)
	}

	artifact := sourceShapeTypeSpec(file, "Artifact")
	if artifact == nil {
		t.Fatal("Artifact struct is not declared in artifact.go")
	}
	fields, ok := artifact.Type.(*ast.StructType)
	if !ok {
		t.Fatal("Artifact is not a struct")
	}

	for _, want := range []struct {
		name string
		typ  string
		tag  string
	}{
		{"ArtifactSchema", "int", `json:"artifact_schema,omitempty" yaml:"artifact_schema,omitempty"`},
		{"ArtifactSchemaError", "string", `json:"artifact_schema_error,omitempty" yaml:"-"`},
		{"ArtifactSchemaUnsupported", "bool", `json:"artifact_schema_unsupported,omitempty" yaml:"-"`},
	} {
		field, found := sourceShapeStructField(fields, want.name)
		if !found {
			t.Errorf("Artifact.%s is not declared in artifact.go", want.name)
			continue
		}
		if sourceShapeExpr(field.Type) != want.typ {
			t.Errorf("Artifact.%s type = %s, want %s", want.name, sourceShapeExpr(field.Type), want.typ)
		}
		gotTag := ""
		if field.Tag != nil {
			gotTag = strings.Trim(field.Tag.Value, "`")
		}
		if gotTag != want.tag {
			t.Errorf("Artifact.%s tag = %q, want %q", want.name, gotTag, want.tag)
		}
	}

	if !sourceShapeHasIntConst(file, "ArtifactSchema", "1") {
		t.Error("supported ArtifactSchema constant with value 1 is not declared in artifact.go")
	}
	if !sourceShapeHasVar(file, "supportedArtifactSchema") {
		t.Error("supportedArtifactSchema internal test seam is not declared in artifact.go")
	}
}

func sourceShapeTypeSpec(file *ast.File, name string) *ast.TypeSpec {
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

func sourceShapeStructField(structType *ast.StructType, name string) (*ast.Field, bool) {
	for _, field := range structType.Fields.List {
		for _, candidate := range field.Names {
			if candidate.Name == name {
				return field, true
			}
		}
	}
	return nil, false
}

func sourceShapeExpr(expr ast.Expr) string {
	ident, ok := expr.(*ast.Ident)
	if !ok {
		return "?"
	}
	return ident.Name
}

func sourceShapeHasIntConst(file *ast.File, namePart string, value string) bool {
	for _, declaration := range file.Decls {
		gen, ok := declaration.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok || len(valueSpec.Names) != len(valueSpec.Values) {
				continue
			}
			for i, name := range valueSpec.Names {
				literal, ok := valueSpec.Values[i].(*ast.BasicLit)
				if ok && strings.Contains(name.Name, namePart) && literal.Value == value {
					return true
				}
			}
		}
	}
	return false
}

func sourceShapeHasVar(file *ast.File, namePart string) bool {
	for _, declaration := range file.Decls {
		gen, ok := declaration.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, name := range valueSpec.Names {
				if strings.Contains(name.Name, namePart) {
					return true
				}
			}
		}
	}
	return false
}
