package schemacontract

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/docline"
)

const b10Reference = "docs/design-docs/artifact-schema-contract.md"

func TestU224A10_ContractReferenceDoclineShape(t *testing.T) {
	root := b10Root(t)
	raw := b10Document(t, root)
	document, err := docline.Decode(raw)
	require.NoError(t, err)
	assert.True(t, document.HasFrontmatter, "B10 contract reference must have docline frontmatter")
	assert.Equal(t, "design", document.Frontmatter["doc_type"], "B10 contract reference must be classified as design")
	assert.Equal(t, b10Reference, document.Frontmatter["source"], "B10 contract reference must name its own source")
	assert.NotEmpty(t, document.Frontmatter["title"], "B10 contract reference must have a title")
	assert.Equal(t, "1.0", document.Frontmatter["schema_version"], "B10 contract reference must use docline schema 1.0")
	findings, err := docline.LintTree(docline.Options{
		Root: root, Path: b10Reference, Profile: docline.ProfileAuthoring,
		Rules: docline.RuleSet{Structural: true},
	})
	require.NoError(t, err)
	assert.Empty(t, findings, "B10 contract reference must pass the docline authoring and structural gates")
	assert.True(t, strings.HasSuffix(string(raw), "\n"), "B10 contract reference must end in a newline")

	sections := map[string]*regexp.Regexp{
		"contract or command surface": regexp.MustCompile(`(?im)^#{1,3} .*\b(contract|commands|command surface)\b`),
		"finding codes":               regexp.MustCompile(`(?im)^#{1,3} .*\b(findings?|codes?|diagnostics)\b`),
		"upgrade notes":               regexp.MustCompile(`(?im)^#{1,3} .*\b(upgrade|compatibility|migration)\b`),
		"GSD prerequisite":            regexp.MustCompile(`(?im)^#{1,3} .*\bGSD\b`),
	}
	for _, tc := range []struct {
		name string
		re   *regexp.Regexp
	}{{"contract or command surface", sections["contract or command surface"]},
		{"finding codes", sections["finding codes"]}, {"upgrade notes", sections["upgrade notes"]},
		{"GSD prerequisite", sections["GSD prerequisite"]}} {
		assert.Regexp(t, tc.re, string(document.Body), "B10 reference is missing a heading for %s", tc.name)
	}
}

func TestU224A10_FindingCodesAndSurfaceContract(t *testing.T) {
	root := b10Root(t)
	document := string(b10Document(t, root))
	rows := b10FindingRows(document)
	for _, tc := range []struct {
		code     string
		severity string
	}{
		{"artifact_skipped", "error"},
		{"artifact_schema_invalid", "error"},
		{"artifact_schema_newer_than_workspace", "error"},
		{"artifact_schema_unsupported", "error"},
		{"workspace_schema_record_invalid", "error"},
		{"workspace_schema_encoding_invalid", "error"},
		{"workspace_schema_mismatch", "error"},
		{"workspace_schema_unsupported", "error"},
		{"symlink_refused", "error"},
		{"verification_limit_exceeded", "error"},
		{"size_invalid", "warning"},
		{"complexity_invalid", "warning"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			row, exists := rows[tc.code]
			if assert.True(t, exists, "B10 finding-code table must document %s", tc.code) {
				assert.Contains(t, strings.ToLower(row), tc.severity, "B10 must document the severity of %s", tc.code)
				assert.Greater(t, len(strings.TrimSpace(row)), 25, "B10 must explain the meaning or recovery of %s", tc.code)
				if tc.severity == "warning" {
					assert.Contains(t, strings.ToLower(row), "error", "B10 must distinguish active error from archived warning for %s", tc.code)
					assert.Contains(t, strings.ToLower(row), "archiv", "B10 must identify archived records for %s", tc.code)
				}
			}
		})
	}

	emitted, dynamicSizing := b10SourceFindingCodes(t)
	for code := range emitted {
		assert.Contains(t, rows, code, "B10 finding-code table must stay aligned with verify.go: %s", code)
	}
	assert.True(t, dynamicSizing, "verify.go must retain the size/complexity finding code construction documented by B10")

	for _, tc := range []struct {
		name  string
		terms []string
	}{
		{"CLI and MCP commands", []string{"schema show --format json", "schema verify --format json", "backlogit_schema_show", "backlogit_schema_verify"}},
		{"show shape", []string{"contract_format", "tool_version", "contracts", "artifact-schema", "reads", "writes", "workspace"}},
		{"verify shape", []string{"supported", "ok", "total", "truncated", "findings", "code", "severity", "path", "id", "detail"}},
		{"safety and semantics", []string{"read-only", "warning", "error", "skipped", "symlink", "reparse"}},
	} {
		for _, term := range tc.terms {
			assert.Contains(t, strings.ToLower(document), strings.ToLower(term), "B10 %s must document %s", tc.name, term)
		}
	}
	for _, tc := range []struct {
		name    string
		pattern string
	}{
		{"clean exit 0", `(?im)(?:\b0\b[^\n|]*(?:no error|clean|warning|success)|(?:no error|clean|warning|success)[^\n|]*\b0\b)`},
		{"finding exit 1", `(?im)(?:\b1\b[^\n|]*(?:error|finding)|(?:error|finding)[^\n|]*\b1\b)`},
		{"operational exit 2", `(?im)(?:\b2\b[^\n|]*(?:could not run|cannot run|operational|unavailable)|(?:could not run|cannot run|operational|unavailable)[^\n|]*\b2\b)`},
		{"MCP findings vs operational errors", `(?im)(?:normal result|ok: false|error only|operational error)`},
	} {
		assert.Regexp(t, tc.pattern, document, "B10 must explain %s", tc.name)
	}
}

func TestU224A10_UpgradeAndGSDPrerequisite(t *testing.T) {
	root := b10Root(t)
	document := string(b10Document(t, root))
	for _, tc := range []struct {
		name    string
		pattern string
	}{
		{"schema 1 legacy default", `(?i)(?:absent|missing|omitted|unstamped).{0,70}(?:schema 1|defaults? to 1)|(?:schema 1|defaults? to 1).{0,70}(?:absent|missing|omitted|unstamped)`},
		{"stamp on next write", `(?i)(?:next|every|subsequent|future).{0,45}(?:write|rewrite)|(?:write|rewrite).{0,45}(?:stamp|artifact_schema)`},
		{"no automatic rewrite", `(?i)(?:no|not|never|without).{0,60}(?:automat|bulk|rewrite|migration)|(?:automat|bulk|rewrite|migration).{0,60}(?:no|not|never|without)`},
		{"old binary version", `(?i)1\.13\.0`},
		{"first stamping version", `(?i)1\.14\.0`},
		{"schema 2 barrier", `(?i)(?:schema 2|schema\s*` + "`2`" + `).{0,100}(?:barrier|migration)|(?:barrier|migration).{0,100}(?:schema 2|schema\s*` + "`2`" + `)`},
		{"GSD prerequisite", `(?i)GSD`},
		{"GSD docs-only lifecycle protection", `(?i)docs-only.{0,80}(?:lifecycle|frontmatter)|(?:lifecycle|frontmatter).{0,80}docs-only`},
		{"GSD protection finding", `LIFECYCLE_PROTECTED_FRONTMATTER_CHANGED`},
		{"GSD must ignore the stamp before pinning", `(?i)(?:ignore|exclu|allow).{0,80}(?:stamp|artifact_schema)|(?:stamp|artifact_schema).{0,80}(?:ignore|exclu|allow)`},
		{"GSD pinned pre-stamp binary during R1/R2 closure", `(?i)pre[- ]stamp.{0,80}(?:binary|closure)|(?:binary|closure).{0,80}pre[- ]stamp`},
		{"guards not yet operative", `(?i)not (?:yet )?(?:operative|enforced|active)|not (?:yet )?in effect`},
		{"GSD step 2 external", `(?i)(?:GSD|external).{0,100}(?:step 2|step two)|(?:step 2|step two).{0,100}(?:GSD|external)`},
	} {
		assert.Regexp(t, tc.pattern, document, "B10 upgrade notes must explain %s", tc.name)
	}
	for _, target := range []string{
		"../plans/2026-12-24-artifact-schema-contract-plan.md",
		"../decisions/2026-12-24-artifact-schema-contract-deliberation.md",
		"backlogit-task-schema-v2-requirements.md",
		"../../schemas/artifact/1.schema.json",
	} {
		assert.Contains(t, document, "]("+target+")", "B10 must link the %s reference", target)
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(filepath.Join(filepath.Dir(b10Reference), target))))
		assert.NoError(t, err, "B10 link target must exist: %s", target)
	}
}

func b10Root(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	return root
}

func b10Document(t *testing.T, root string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(b10Reference)))
	require.NoError(t, err, "B10 contract reference is not published at %s", b10Reference)
	return data
}

func b10FindingRows(document string) map[string]string {
	rows := make(map[string]string)
	codePattern := regexp.MustCompile("^[a-z][a-z0-9_]+$")
	for _, line := range strings.Split(document, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") || !strings.HasSuffix(line, "|") {
			continue
		}
		columns := strings.Split(strings.Trim(line, "|"), "|")
		if len(columns) < 3 {
			continue
		}
		code := strings.Trim(strings.TrimSpace(columns[0]), "`")
		if codePattern.MatchString(code) {
			rows[code] = strings.Join(columns[1:], " ")
		}
	}
	return rows
}

func b10SourceFindingCodes(t *testing.T) (map[string]bool, bool) {
	t.Helper()
	source, err := parser.ParseFile(token.NewFileSet(), "verify.go", nil, 0)
	require.NoError(t, err)
	codes := make(map[string]bool)
	dynamicSizing := false
	ast.Inspect(source, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if fn, ok := call.Fun.(*ast.Ident); ok && fn.Name == "addVerificationFinding" && len(call.Args) >= 3 {
			switch code := call.Args[2].(type) {
			case *ast.BasicLit:
				if code.Kind == token.STRING {
					value, err := strconv.Unquote(code.Value)
					require.NoError(t, err)
					codes[value] = true
				}
			case *ast.BinaryExpr:
				field, fieldOK := code.X.(*ast.SelectorExpr)
				suffix, suffixOK := code.Y.(*ast.BasicLit)
				if fieldOK && suffixOK && field.Sel.Name == "key" && suffix.Value == `"_invalid"` && code.Op == token.ADD {
					dynamicSizing = true
				}
			}
		}
		return true
	})
	return codes, dynamicSizing
}
