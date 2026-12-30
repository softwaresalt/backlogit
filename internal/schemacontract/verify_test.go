package schemacontract

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	blerrors "github.com/softwaresalt/backlogit/internal/errors"
)

func TestB05VerificationReadOnlyAndFindings(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "artifact-schema.yaml"), []byte("contract_format: \"1\"\nartifact_schema: 1\n"), 0o600))
	artifacts := map[string]string{
		"bad.md":  "artifact_schema: \"2\"\n",
		"new.md":  "artifact_schema: 2\n",
		"good.md": "artifact_schema: 1\n",
		"old.md":  "",
	}
	for name, stamp := range artifacts {
		data := "---\nid: " + name + "\ntitle: Test\nstatus: queued\nartifact_type: task\n" + stamp + "---\n"
		require.NoError(t, os.WriteFile(filepath.Join(storage, "queue", name), []byte(data), 0o600))
	}
	before := map[string]string{}
	for _, name := range []string{"artifact-schema.yaml", "config.yaml", "queue/bad.md", "queue/new.md", "queue/good.md", "queue/old.md"} {
		data, err := os.ReadFile(filepath.Join(storage, filepath.FromSlash(name)))
		require.NoError(t, err)
		before[name] = string(data)
	}
	report, err := Verify(context.Background(), root)
	require.NoError(t, err)
	assert.False(t, report.OK)
	assert.Equal(t, 3, report.Total)
	assert.Equal(t, []string{"artifact_schema_invalid", "artifact_schema_newer_than_workspace", "artifact_schema_unsupported"}, []string{report.Findings[0].Code, report.Findings[1].Code, report.Findings[2].Code})
	assert.Equal(t, "queue/bad.md", report.Findings[0].Path)
	assert.Equal(t, "bad.md", report.Findings[0].ID)
	assert.Equal(t, "error", report.Findings[0].Severity)
	assert.NotEmpty(t, report.Findings[0].Detail)
	for name, data := range before {
		got, err := os.ReadFile(filepath.Join(storage, filepath.FromSlash(name)))
		require.NoError(t, err)
		assert.Equal(t, data, string(got))
	}
	_, err = os.Stat(filepath.Join(storage, "backlogit.db"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestB05VerificationWorkspaceContractAndBounds(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3-schema3\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "artifact-schema.yaml"), []byte("contract_format: \"1\"\nartifact_schema: 2\n"), 0o600))
	for _, name := range []string{"a.md", "b.md"} {
		data := "---\nid: " + name + "\ntitle: Test\nstatus: queued\nartifact_type: task\nartifact_schema: 4\n---\n"
		require.NoError(t, os.WriteFile(filepath.Join(storage, "queue", name), []byte(data), 0o600))
	}
	limits := defaultVerificationLimits()
	limits.maxFindings = 2
	report, err := verifyWithLimits(context.Background(), root, limits)
	require.NoError(t, err)
	assert.False(t, report.OK)
	assert.True(t, report.Truncated)
	assert.Equal(t, 6, report.Total)
	assert.Len(t, report.Findings, 2)
	assert.Equal(t, "3", report.Workspace)
	assert.Equal(t, "workspace_schema_mismatch", report.Findings[0].Code)
	assert.Equal(t, "workspace_schema_unsupported", report.Findings[1].Code)

	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: invalid\n"), 0o600))
	report, err = Verify(context.Background(), root)
	require.NoError(t, err)
	require.NotEmpty(t, report.Findings)
	assert.Equal(t, "workspace_schema_encoding_invalid", report.Findings[0].Code)

	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "queue", "a.md"), []byte("---\nid: a.md\n---\n"+strings.Repeat("x", 120)), 0o600))
	limits = defaultVerificationLimits()
	limits.maxBytes = 100
	report, err = verifyWithLimits(context.Background(), root, limits)
	require.NoError(t, err)
	assert.True(t, report.Truncated)
	assert.Contains(t, report.Findings, Finding{Code: "verification_limit_exceeded", Severity: "error", Path: "queue/a.md", ID: "", Detail: "Verification input exceeded a safety bound."})
}

func TestB05VerificationRefusesSymlinks(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret.md"), []byte("private"), 0o600))
	if err := os.Symlink(outside, filepath.Join(storage, "queue", "redirect")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	report, err := Verify(context.Background(), root)
	require.NoError(t, err)
	assert.False(t, report.OK)
	require.Len(t, report.Findings, 1)
	assert.Equal(t, "symlink_refused", report.Findings[0].Code)
	assert.Equal(t, "queue/redirect", report.Findings[0].Path)
	assert.NotContains(t, report.Findings[0].Detail, "private")
}

func TestB05VerificationRefusesNestedRouteRedirects(t *testing.T) {
	for _, kind := range []string{"symlink", "junction"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			storage := filepath.Join(root, ".backlogit")
			require.NoError(t, os.MkdirAll(storage, 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(storage, "registry.yaml"), []byte("directories:\n  - path: routed/nested\n"), 0o600))
			outside := t.TempDir()
			require.NoError(t, os.MkdirAll(filepath.Join(outside, "nested"), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(outside, "nested", "secret.md"), []byte("---\nid: private\nartifact_schema: 99\n---\n"), 0o600))
			link := filepath.Join(storage, "routed")
			switch kind {
			case "symlink":
				if err := os.Symlink(outside, link); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			case "junction":
				if runtime.GOOS != "windows" {
					t.Skip("junctions are Windows-specific")
				}
				if err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).Run(); err != nil {
					t.Skipf("junctions unavailable: %v", err)
				}
			}

			report, err := Verify(context.Background(), root)
			require.NoError(t, err)
			assert.False(t, report.OK)
			require.Len(t, report.Findings, 1)
			assert.Equal(t, "symlink_refused", report.Findings[0].Code)
			assert.Equal(t, "routed", report.Findings[0].Path)
			assert.NotContains(t, report.Findings[0].Detail, "private")
		})
	}
}

func TestB05VerificationInputRedirectsAndBounds(t *testing.T) {
	for _, name := range []string{"registry.yaml", "artifact-schema.yaml"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			storage := filepath.Join(root, ".backlogit")
			require.NoError(t, os.MkdirAll(storage, 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
			path := filepath.Join(storage, name)
			valid := "directories:\n  - path: queue\n"
			if name == "artifact-schema.yaml" {
				valid = "contract_format: \"1\"\nartifact_schema: 1\n"
			}
			require.NoError(t, os.WriteFile(path, []byte(valid), 0o600))
			limits := defaultVerificationLimits()
			limits.maxBytes = int64(len(valid))
			report, err := verifyWithLimits(context.Background(), root, limits)
			require.NoError(t, err)
			assert.True(t, report.OK)
			assert.Empty(t, report.Findings)

			limits.maxBytes--
			report, err = verifyWithLimits(context.Background(), root, limits)
			require.NoError(t, err)
			assert.False(t, report.OK)
			assert.True(t, report.Truncated)
			require.NotEmpty(t, report.Findings)
			assert.Equal(t, "verification_limit_exceeded", report.Findings[0].Code)
			assert.Equal(t, name, report.Findings[0].Path)

			require.NoError(t, os.Remove(path))
			target := filepath.Join(t.TempDir(), "target")
			require.NoError(t, os.WriteFile(target, []byte(valid), 0o600))
			if err := os.Symlink(target, path); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			report, err = Verify(context.Background(), root)
			require.NoError(t, err)
			assert.False(t, report.OK)
			require.NotEmpty(t, report.Findings)
			assert.Equal(t, "symlink_refused", report.Findings[0].Code)
			assert.Equal(t, name, report.Findings[0].Path)
		})
	}
}

func TestB05VerificationReadsBoundedBytesWithoutRedirects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input")
	require.NoError(t, os.Mkdir(path, 0o755))
	data, err := readVerificationFile(path, 100)
	require.NoError(t, err)
	assert.Nil(t, data)
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.WriteFile(path, []byte("data"), 0o600))
	for _, tt := range []struct {
		name string
		max  int64
		want []byte
	}{
		{name: "exact limit", max: 4, want: []byte("data")},
		{name: "over limit", max: 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readVerificationFile(path, tt.max)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target")
	require.NoError(t, os.WriteFile(target, []byte("private"), 0o600))
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err = readVerificationFile(path, 100)
	assert.ErrorIs(t, err, errVerificationRedirect)
}

func TestB05VerificationIgnoresUnconfiguredRedirects(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(storage, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "registry.yaml"), []byte("directories:\n  - path: routed/nested\n"), 0o600))
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret.md"), []byte("private"), 0o600))
	if err := os.Symlink(outside, filepath.Join(storage, "unrelated")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	report, err := Verify(context.Background(), root)
	require.NoError(t, err)
	assert.True(t, report.OK)
	assert.Empty(t, report.Findings)
}

func TestR2VerificationRefusesRedirectedAncestor(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "private.md"), []byte("private"), 0o600))
	for _, tc := range []struct {
		name   string
		target string
	}{
		{"outside", outside},
		{"inside", filepath.Join(storage, "queue")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "inside" {
				require.NoError(t, os.WriteFile(filepath.Join(tc.target, "private.md"), []byte("private"), 0o600))
			}
			link := filepath.Join(storage, "queue", tc.name)
			if err := os.Symlink(tc.target, link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			_, err := readVerificationFile(filepath.Join(link, "private.md"), 100)
			assert.ErrorIs(t, err, errVerificationRedirect)
		})
	}
	if runtime.GOOS == "windows" {
		link := filepath.Join(storage, "queue", "junction")
		if err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).Run(); err == nil {
			_, err := readVerificationFile(filepath.Join(link, "private.md"), 100)
			assert.ErrorIs(t, err, errVerificationRedirect)
		}
	}
}

func TestR2VerificationExplicitMissingSelectionDoesNotFallBack(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(storage, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlog")
	_, err := Verify(context.Background(), root)
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.ErrorContains(t, err, ".backlog")
}

func TestR2VerificationPrunesExcludedDirectories(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "reports", "nested"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "templates"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "reports", "nested", "broken.md"), []byte("---\ninvalid\n"), 0o600))
	report, err := Verify(context.Background(), root)
	require.NoError(t, err)
	assert.True(t, report.OK)
	assert.Empty(t, report.Findings)
	// A callback observing an excluded directory must not read its children.
	// WalkDir's post-order file entry is therefore absent from the result.
	if runtime.GOOS == "windows" {
		return
	}
	require.NoError(t, os.Chmod(filepath.Join(storage, "reports"), 0))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(storage, "reports"), 0o755) })
	if _, err := os.ReadDir(filepath.Join(storage, "reports")); err == nil {
		t.Skip("current user can read directories without permissions")
	}
	report, err = Verify(context.Background(), root)
	require.NoError(t, err)
	assert.True(t, report.OK)
}

func TestR2ShowReadsRequirementWithoutConfig(t *testing.T) {
	for _, dir := range []string{".backlog", ".backlogit"} {
		t.Run(dir, func(t *testing.T) {
			root := t.TempDir()
			storage := filepath.Join(root, dir)
			require.NoError(t, os.MkdirAll(storage, 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(storage, "artifact-schema.yaml"), []byte("contract_format: \"1\"\nartifact_schema: 99\n"), 0o600))
			contract, err := BuildContract(root)
			require.NoError(t, err)
			assert.Equal(t, "99", contract.Contracts["artifact-schema"].Workspace)
			contract, err = BuildContract(storage)
			require.NoError(t, err)
			assert.Equal(t, "99", contract.Contracts["artifact-schema"].Workspace)
		})
	}
}

func TestB05VerificationStorageAmbiguityWithoutConfig(t *testing.T) {
	root := t.TempDir()
	for _, candidate := range []string{".backlog", ".backlogit"} {
		require.NoError(t, os.Mkdir(filepath.Join(root, candidate), 0o755))
	}
	report, err := Verify(context.Background(), root)
	require.ErrorIs(t, err, blerrors.ErrAmbiguousWorkspaceRoot)
	assert.ErrorContains(t, err, "BACKLOGIT_WORKSPACE_DIR")
	assert.Equal(t, 0, report.Total)
	_, err = BuildContract(root)
	require.ErrorIs(t, err, blerrors.ErrAmbiguousWorkspaceRoot)

	t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlog")
	report, err = Verify(context.Background(), root)
	require.NoError(t, err)
	assert.True(t, report.OK)
	require.NoError(t, os.WriteFile(filepath.Join(root, ".backlog", "artifact-schema.yaml"), []byte("contract_format: \"1\"\nartifact_schema: 99\n"), 0o600))
	report, err = Verify(context.Background(), root)
	require.NoError(t, err)
	assert.Equal(t, "99", report.Workspace)
	assert.False(t, report.OK)
}

func TestB05VerificationConfiguredStorageWinsOverConfiglessSibling(t *testing.T) {
	root := t.TempDir()
	for _, candidate := range []string{".backlog", ".backlogit"} {
		require.NoError(t, os.Mkdir(filepath.Join(root, candidate), 0o755))
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, ".backlogit", "config.yaml"), []byte("bug_level: 3-schema2\n"), 0o600))
	report, err := Verify(context.Background(), root)
	require.NoError(t, err)
	assert.False(t, report.OK)
	assert.Equal(t, "2", report.Workspace)
	require.NotEmpty(t, report.Findings)
	assert.Equal(t, "workspace_schema_unsupported", report.Findings[0].Code)
	require.NoError(t, os.WriteFile(filepath.Join(root, ".backlog", "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	_, err = Verify(context.Background(), root)
	require.ErrorIs(t, err, blerrors.ErrAmbiguousWorkspaceRoot)
}

func TestB05VerificationRootAncestorRedirect(t *testing.T) {
	for _, kind := range []string{"workspace", "storage", "file"} {
		t.Run(kind, func(t *testing.T) {
			base := t.TempDir()
			real := filepath.Join(base, "real")
			storage := filepath.Join(real, ".backlogit")
			require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(storage, "queue", "private.md"), []byte("private"), 0o600))
			link := filepath.Join(base, "redirect")
			verificationTestDirectoryLink(t, real, link)
			switch kind {
			case "workspace":
				report, err := Verify(context.Background(), link)
				require.NoError(t, err)
				assert.False(t, report.OK)
				require.NotEmpty(t, report.Findings)
				assert.Equal(t, "artifact_skipped", report.Findings[0].Code)
			case "storage":
				report, err := Verify(context.Background(), filepath.Join(link, ".backlogit"))
				require.NoError(t, err)
				assert.False(t, report.OK)
				require.NotEmpty(t, report.Findings)
				assert.Equal(t, "artifact_skipped", report.Findings[0].Code)
			case "file":
				data, err := readVerificationFile(filepath.Join(link, ".backlogit", "queue", "private.md"), 100)
				require.NoError(t, err)
				assert.Equal(t, "private", string(data))
			}
		})
	}
}

func TestB05VerificationWorkspaceMustBeDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(path, []byte("file"), 0o600))
	_, err := Verify(context.Background(), path)
	require.ErrorIs(t, err, fs.ErrInvalid)
	assert.NotErrorIs(t, err, errVerificationRedirect)
}

func TestB05VerificationWalkInspectionErrorsSurface(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
	injected := fs.ErrPermission
	walk := func(_ fs.FS, _ string, fn fs.WalkDirFunc) error {
		return fn("queue/unreadable", nil, injected)
	}
	report := VerificationReport{OK: true}
	storageRoot := verificationRoot(storage)
	err := scanVerificationArtifactsWithWalk(context.Background(), &storageRoot, nil, 1, &report, defaultVerificationLimits(), walk)
	require.ErrorIs(t, err, injected)
	assert.ErrorContains(t, err, "walk verification artifact")
	assert.True(t, report.OK)
	assert.Empty(t, report.Findings)
}

func TestB05VerificationRejectsPathTraversal(t *testing.T) {
	root := verificationRoot(t.TempDir())
	for _, path := range []string{"../outside.md", "queue/../../outside.md", `queue\..\outside.md`, "/outside.md", "C:/outside.md"} {
		t.Run(path, func(t *testing.T) {
			_, err := statVerificationPath(&root, path)
			assert.ErrorIs(t, err, fs.ErrInvalid)
		})
	}
}

func TestB05VerificationRefusesStorageRedirect(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	link := filepath.Join(root, ".backlogit")
	verificationTestDirectoryLink(t, outside, link)
	for _, path := range []string{root, link} {
		report, err := Verify(context.Background(), path)
		require.NoError(t, err)
		assert.False(t, report.OK)
		require.Len(t, report.Findings, 1)
		assert.Equal(t, "symlink_refused", report.Findings[0].Code)
		assert.Equal(t, ".backlogit", report.Findings[0].Path)
	}
}

func TestB05VerificationWindowsJunctionRefusal(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("junctions are Windows-specific")
	}
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "private.md"), []byte("private"), 0o600))
	link := filepath.Join(storage, "queue", "junction")
	require.NoError(t, exec.Command("cmd", "/c", "mklink", "/J", link, outside).Run())
	report, err := Verify(context.Background(), root)
	require.NoError(t, err)
	assert.False(t, report.OK)
	require.Len(t, report.Findings, 1)
	assert.Equal(t, "symlink_refused", report.Findings[0].Code)
	assert.Equal(t, "queue/junction", report.Findings[0].Path)
}

func TestB05VerificationWindowsSubstAncestorAllowed(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("subst is Windows-specific")
	}
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	var drive string
	for _, candidate := range []string{"Z:", "Y:", "X:", "W:", "V:"} {
		if _, err := os.Stat(candidate + `\`); !os.IsNotExist(err) {
			continue
		}
		if err := exec.Command("subst", candidate, root).Run(); err == nil {
			drive = candidate
			t.Cleanup(func() { assert.NoError(t, exec.Command("subst", drive, "/D").Run()) })
			break
		}
	}
	if drive == "" {
		t.Skip("no subst drive is available")
	}
	for _, path := range []string{drive + `\`, filepath.Join(drive+`\`, ".backlogit")} {
		report, err := Verify(context.Background(), path)
		require.NoError(t, err)
		assert.True(t, report.OK)
		assert.Empty(t, report.Findings)
	}
}

func verificationTestDirectoryLink(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if err := exec.Command("cmd", "/c", "mklink", "/J", link, target).Run(); err != nil {
			t.Skipf("junctions unavailable: %v", err)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}
