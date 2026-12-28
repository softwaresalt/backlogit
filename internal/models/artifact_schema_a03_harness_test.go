package models

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestU223A03_ArtifactSchemaRewriteGuardDeclarations(t *testing.T) {
	fset := token.NewFileSet()
	guardFile, err := parser.ParseFile(fset, "artifact_schema.go", nil, 0)
	if err != nil {
		t.Fatalf("artifact schema rewrite guard is not declared in artifact_schema.go: %v", err)
	}
	if !sourceShapeFunction(guardFile, "ValidateArtifactSchemaRewrite") {
		t.Fatal("ValidateArtifactSchemaRewrite function is not declared in artifact_schema.go")
	}

	errorFile, err := parser.ParseFile(fset, "../errors/errors.go", nil, 0)
	if err != nil {
		t.Fatalf("parse errors.go: %v", err)
	}
	for _, name := range []string{
		"ErrArtifactSchemaUnsupported",
		"ErrArtifactSchemaInvalid",
		"ErrArtifactSchemaLowering",
	} {
		if !sourceShapeVar(errorFile, name) {
			t.Errorf("%s sentinel is not declared in errors.go", name)
		}
	}
}

func sourceShapeFunction(file *ast.File, name string) bool {
	for _, declaration := range file.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if ok && fn.Recv == nil && fn.Name.Name == name {
			return true
		}
	}
	return false
}

func sourceShapeVar(file *ast.File, name string) bool {
	for _, declaration := range file.Decls {
		gen, ok := declaration.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			values, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, candidate := range values.Names {
				if candidate.Name == name {
					return true
				}
			}
		}
	}
	return false
}
