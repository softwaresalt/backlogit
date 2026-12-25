package core

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestU223A07_SectionRewriteDeclarationShape(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "artifact_section_write.go", nil, 0)
	if err != nil {
		t.Fatalf("artifact section rewrite operation is not declared in artifact_section_write.go: %v", err)
	}
	for _, declaration := range file.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || !fn.Name.IsExported() {
			continue
		}
		name := strings.ToLower(fn.Name.Name)
		if strings.Contains(name, "section") && strings.Contains(name, "write") {
			return
		}
	}
	t.Fatal("exported section write operation is not declared in artifact_section_write.go")
}
