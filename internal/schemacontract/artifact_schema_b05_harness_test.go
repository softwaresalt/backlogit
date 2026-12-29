package schemacontract

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestU224A05_VerifyEngineDeclaration(t *testing.T) {
	file := b05Source(t)
	if file == nil {
		return
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !fn.Name.IsExported() || fn.Name.Name != "Verify" {
			continue
		}
		if fn.Type.Params == nil || len(fn.Type.Params.List) != 2 {
			t.Error("Verify must accept a context and workspace path")
		}
		if fn.Type.Results == nil || len(fn.Type.Results.List) != 2 {
			t.Error("Verify must return a report and error")
		}
		return
	}
	t.Error("Verify is not declared in verify.go")
}

func TestU224A05_VerificationReportShape(t *testing.T) {
	file := b05Source(t)
	if file == nil {
		return
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "Verify" || fn.Type.Results == nil || len(fn.Type.Results.List) != 2 {
			continue
		}
		report, ok := fn.Type.Results.List[0].Type.(*ast.Ident)
		if !ok {
			t.Error("Verify must return a named report type")
			return
		}
		fields := b05StructFields(file, report.Name)
		for _, key := range []string{"contract_format", "supported", "workspace", "ok", "total", "truncated", "findings"} {
			if _, exists := fields[key]; !exists {
				t.Errorf("verification report must expose %s", key)
			}
		}
		return
	}
	t.Error("Verify is not declared in verify.go; verification report shape cannot be inspected")
}

func TestU224A05_FindingShape(t *testing.T) {
	file := b05Source(t)
	if file == nil {
		return
	}
	fields := b05StructFields(file, "Finding")
	for _, key := range []string{"code", "severity", "path", "id", "detail"} {
		if _, exists := fields[key]; !exists {
			t.Errorf("finding must expose %s", key)
		}
	}
	if len(fields) == 0 {
		t.Error("Finding struct is not declared in verify.go")
	}
}

func b05Source(t *testing.T) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "verify.go", nil, 0)
	if err != nil {
		t.Errorf("Verify engine is not declared in verify.go: %v", err)
		return nil
	}
	return file
}

func b05StructFields(file *ast.File, name string) map[string]string {
	for _, decl := range file.Decls {
		generic, ok := decl.(*ast.GenDecl)
		if !ok || generic.Tok != token.TYPE {
			continue
		}
		for _, spec := range generic.Specs {
			typ, ok := spec.(*ast.TypeSpec)
			if !ok || typ.Name.Name != name {
				continue
			}
			st, ok := typ.Type.(*ast.StructType)
			if !ok {
				continue
			}
			fields := make(map[string]string)
			for _, field := range st.Fields.List {
				if field.Tag == nil {
					continue
				}
				tag := strings.Trim(field.Tag.Value, "`\"")
				tag = strings.ReplaceAll(tag, `\"`, `"`)
				value := fieldTag(tag, "json")
				if value != "" && len(field.Names) > 0 {
					fields[value] = field.Names[0].Name
				}
			}
			return fields
		}
	}
	return nil
}

func fieldTag(tag, key string) string {
	for tag != "" {
		var name string
		i := 0
		for i < len(tag) && tag[i] != ':' {
			i++
		}
		if i == len(tag) {
			return ""
		}
		name, tag = tag[:i], tag[i+1:]
		if len(tag) == 0 || tag[0] != '"' {
			return ""
		}
		tag = tag[1:]
		i = 0
		for i < len(tag) && tag[i] != '"' {
			i++
		}
		if i == len(tag) {
			return ""
		}
		value := tag[:i]
		tag = tag[i+1:]
		if len(tag) > 0 && tag[0] == ' ' {
			tag = tag[1:]
		}
		if name == key {
			for j := range len(value) {
				if value[j] == ',' {
					return value[:j]
				}
			}
			return value
		}
	}
	return ""
}
