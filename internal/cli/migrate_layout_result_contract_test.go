package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestU228U12_LayoutResultObserverDeclaration(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "migrate.go", nil, 0)
	if err != nil {
		t.Fatalf("parse migrate.go: %v", err)
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			typ, ok := spec.(*ast.TypeSpec)
			if !ok || typ.Name.Name != "LayoutResultObserverKey" {
				continue
			}
			record, ok := typ.Type.(*ast.StructType)
			if !ok || record.Fields == nil || len(record.Fields.List) != 0 {
				t.Fatal("LayoutResultObserverKey must be declared as struct{} in migrate.go")
			}
			return
		}
	}
	t.Fatal("LayoutResultObserverKey struct{} is not declared in migrate.go")
}
