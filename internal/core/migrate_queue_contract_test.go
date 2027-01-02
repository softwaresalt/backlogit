package core

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestU228U01_ReportFields(t *testing.T) {
	file := u228U01Parse(t)
	report := u228U01Struct(t, file, "MigrationReport")
	for _, field := range []struct{ name, typ string }{
		{"RehydrationAttempted", "bool"},
		{"ArtifactsRehydrated", "int"},
		{"RehydrationError", "error"},
		{"RollbackOutcome", "string"},
	} {
		u228U01Field(t, report, "MigrationReport", field.name, field.typ, "")
	}
}

func TestU228U01_TypedSafetyRecords(t *testing.T) {
	file := u228U01Parse(t)
	state := u228U01Struct(t, file, "migrationLayoutState")
	for _, field := range []struct{ name, typ, tag string }{
		{"Version", "int", "version"},
		{"RunID", "string", "run_id"},
		{"Phase", "string", "phase"},
		{"Proof", "string", "proof"},
		{"Entries", "", "entries"},
	} {
		f := u228U01Field(t, state, "migrationLayoutState", field.name, field.typ, field.tag)
		if field.name == "Entries" && f != nil {
			typ, ok := f.Type.(*ast.ArrayType)
			if !ok || typ.Len != nil || !strings.Contains(u228U01Expr(typ.Elt), "migration") {
				t.Errorf("migrationLayoutState.Entries must be a slice of typed migration entries; got %s", u228U01Expr(f.Type))
			}
		}
	}
	receipt := u228U01Struct(t, file, "migrationCopyReceipt")
	for _, field := range []struct{ names, typ string }{
		{"SourceSHA256,SHA256,ExpectedSHA256", "string"}, {"SourceIdentity", "string"}, {"DestinationIdentity", "string"},
		{"SourceMode,Mode", "os.FileMode"}, {"DestinationRelative,DestinationRel,DestinationPath,Destination", "string"},
	} {
		u228U01SemanticField(t, receipt, "migrationCopyReceipt", field.names, field.typ)
	}
	copyOps := u228U01Struct(t, file, "migrationCopyOps")
	for _, field := range []string{"Permission,ApplyMode,Chmod,ApplyPermissions", "ParentSync,SyncParent,SyncDirectory", "Observer,Observe,Phase"} {
		f := u228U01SemanticField(t, copyOps, "migrationCopyOps", field, "")
		if f != nil {
			u228U01Callback(t, f.Type, "migrationCopyOps."+f.Names[0].Name)
		}
	}
	layoutOps := u228U01Struct(t, file, "migrationLayoutOps")
	for _, field := range []string{"Copy", "Phase", "Rehydrate"} {
		f := u228U01Field(t, layoutOps, "migrationLayoutOps", field, "", "")
		if f != nil {
			u228U01Callback(t, f.Type, "migrationLayoutOps."+field)
		}
	}
	if state != nil {
		entries := u228U01Field(t, state, "migrationLayoutState", "Entries", "", "entries")
		if entries != nil {
			if array, ok := entries.Type.(*ast.ArrayType); ok {
				if typ, ok := array.Elt.(*ast.Ident); ok {
					entry := u228U01Struct(t, file, typ.Name)
					for _, field := range []struct{ name, typ string }{
						{"from", "string"}, {"to", "string"}, {"expected_sha256", "string"},
						{"source_mode", "int"}, {"source_identity", "string"}, {"destination_identity", "string"},
						{"phase", "string"}, {"destination_created", "bool"}, {"restored_source_identity", "string"},
						{"restored_sha256", "string"},
					} {
						u228U01TaggedField(t, entry, typ.Name, field.name, field.typ)
					}
				}
			}
		}
	}
}

func TestU228U01_ContextFirstCallableSignatures(t *testing.T) {
	file := u228U01Parse(t)
	for _, want := range []struct {
		name, params, results string
	}{
		{"RollbackMigrationWithReport", "context.Context,*Workspace", "*MigrationReport,error"},
		{"writeMigrationIntent", "context.Context,*Workspace,[]migrationStateEntry", "*migrationLayoutState,error"},
		{"MigrateFlatToHierarchicalContext", "context.Context,*Workspace,bool", "*MigrationReport,error"},
	} {
		var function *ast.FuncDecl
		for _, decl := range file.Decls {
			if candidate, ok := decl.(*ast.FuncDecl); ok && candidate.Name.Name == want.name {
				function = candidate
				break
			}
		}
		if function == nil {
			t.Errorf("%s is not declared in migrate_queue.go", want.name)
			continue
		}
		if function.Recv != nil {
			t.Errorf("%s must be receiver-less", want.name)
		}
		if got := u228U01Params(function.Type.Params); got != want.params {
			t.Errorf("%s parameters = %s, want %s", want.name, got, want.params)
		}
		if got := u228U01Params(function.Type.Results); got != want.results {
			t.Errorf("%s results = %s, want %s", want.name, got, want.results)
		}
	}
}

func u228U01Parse(t *testing.T) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "migrate_queue.go", nil, 0)
	if err != nil {
		t.Fatalf("parse migrate_queue.go: %v", err)
	}
	return file
}

func u228U01Struct(t *testing.T, file *ast.File, name string) *ast.StructType {
	t.Helper()
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			typ, ok := spec.(*ast.TypeSpec)
			if !ok || typ.Name.Name != name {
				continue
			}
			if record, ok := typ.Type.(*ast.StructType); ok {
				return record
			}
			t.Errorf("%s is not declared as a struct in migrate_queue.go", name)
			return nil
		}
	}
	t.Errorf("%s struct is not declared in migrate_queue.go", name)
	return nil
}

func u228U01Field(t *testing.T, record *ast.StructType, owner, name, typ, tag string) *ast.Field {
	t.Helper()
	if record == nil {
		return nil
	}
	for _, field := range record.Fields.List {
		for _, ident := range field.Names {
			if ident.Name != name {
				continue
			}
			if typ != "" && u228U01Expr(field.Type) != typ {
				t.Errorf("%s.%s type = %s, want %s", owner, name, u228U01Expr(field.Type), typ)
			}
			if tag != "" {
				if field.Tag == nil || !u228U01HasTag(field.Tag.Value, tag) {
					t.Errorf("%s.%s must carry json:%q", owner, name, tag)
				}
			}
			return field
		}
	}
	t.Errorf("%s.%s is not declared in migrate_queue.go", owner, name)
	return nil
}

func u228U01SemanticField(t *testing.T, record *ast.StructType, owner, names, typ string) *ast.Field {
	t.Helper()
	if record == nil {
		return nil
	}
	for _, name := range strings.Split(names, ",") {
		for _, field := range record.Fields.List {
			for _, ident := range field.Names {
				if ident.Name == name {
					got := u228U01Expr(field.Type)
					if typ != "" && got != typ && (typ != "os.FileMode" || (got != "fs.FileMode" && got != "uint32")) {
						t.Errorf("%s.%s type = %s, want %s", owner, name, got, typ)
					}
					return field
				}
			}
		}
	}
	t.Errorf("%s must declare a typed %s field", owner, names)
	return nil
}

func u228U01TaggedField(t *testing.T, record *ast.StructType, owner, tag, typ string) {
	t.Helper()
	if record == nil {
		return
	}
	for _, field := range record.Fields.List {
		if field.Tag == nil || !u228U01HasTag(field.Tag.Value, tag) {
			continue
		}
		got := u228U01Expr(field.Type)
		if got != typ && (tag != "source_mode" || (got != "os.FileMode" && got != "fs.FileMode" && got != "uint32")) {
			t.Errorf("%s.%s type = %s, want %s", owner, tag, got, typ)
		}
		return
	}
	t.Errorf("%s must declare typed JSON field %q", owner, tag)
}

func u228U01HasTag(raw, tag string) bool {
	return strings.Contains(raw, `json:"`+tag+`"`) || strings.Contains(raw, `json:"`+tag+`,`)
}

func u228U01Callback(t *testing.T, expr ast.Expr, name string) {
	t.Helper()
	fn, ok := expr.(*ast.FuncType)
	if !ok || fn.Params == nil || len(fn.Params.List) == 0 || u228U01Expr(fn.Params.List[0].Type) != "context.Context" {
		t.Errorf("%s must be a context-first function callback; got %s", name, u228U01Expr(expr))
	}
}

func u228U01Params(fields *ast.FieldList) string {
	if fields == nil {
		return ""
	}
	var parts []string
	for _, field := range fields.List {
		count := len(field.Names)
		if count == 0 {
			count = 1
		}
		for range count {
			parts = append(parts, u228U01Expr(field.Type))
		}
	}
	return strings.Join(parts, ",")
}

func u228U01Expr(expr ast.Expr) string {
	switch expr := expr.(type) {
	case *ast.Ident:
		return expr.Name
	case *ast.SelectorExpr:
		return u228U01Expr(expr.X) + "." + expr.Sel.Name
	case *ast.StarExpr:
		return "*" + u228U01Expr(expr.X)
	case *ast.ArrayType:
		return "[]" + u228U01Expr(expr.Elt)
	case *ast.FuncType:
		return "func"
	default:
		return "?"
	}
}
