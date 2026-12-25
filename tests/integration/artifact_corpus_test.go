package integration_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core"
	"github.com/softwaresalt/backlogit/internal/db"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A01_HistoricalArtifactCorpus(t *testing.T) {
	t.Helper()

	repositoryRoot := filepath.Clean(filepath.Join("..", ".."))
	corpusRoot := filepath.Join(repositoryRoot, "tests", "integration", "testdata", "artifact_corpus")

	fixtures := collectArtifactCorpusFixtures(t, corpusRoot)
	require.GreaterOrEqual(t, len(fixtures), 3,
		"historical artifact corpus must represent at least three formats")

	attributes, err := os.ReadFile(filepath.Join(repositoryRoot, ".gitattributes"))
	require.NoError(t, err, "read .gitattributes")
	assert.Contains(t, string(attributes),
		"tests/integration/testdata/artifact_corpus/** -text",
		"historical corpus fixtures must be protected from line-ending conversion")

	workspaceRoot := setupIntegrationWorkspace(t)
	storageRoot := core.WorkspaceStorageRoot(workspaceRoot)
	expected := make(map[string]*models.Artifact, len(fixtures))
	formats := make(map[string]struct{}, len(fixtures))
	archivedWithoutStatus := false

	for _, fixture := range fixtures {
		ext := filepath.Ext(fixture)
		require.NotEmpty(t, ext, "corpus fixture %s must use a non-.md suffix", fixture)
		normalizedExt := strings.ToLower(ext)
		require.NotEqual(t, ".md", normalizedExt,
			"corpus fixture %s must use a non-.md suffix", fixture)
		formats[normalizedExt] = struct{}{}

		raw, readErr := os.ReadFile(fixture)
		require.NoError(t, readErr, "read corpus fixture %s", fixture)
		frontmatter, body, parseErr := models.ParseFrontmatter(string(raw))
		require.NoError(t, parseErr, "parse corpus fixture %s", fixture)
		artifact, convertErr := models.ArtifactFromFrontmatter(frontmatter, body)
		require.NoError(t, convertErr, "decode corpus fixture %s", fixture)
		_, duplicate := expected[artifact.ID]
		require.False(t, duplicate, "corpus fixture ID %s is duplicated", artifact.ID)
		expected[artifact.ID] = artifact

		relative, relativeErr := filepath.Rel(corpusRoot, fixture)
		require.NoError(t, relativeErr, "resolve corpus fixture %s", fixture)
		parts := strings.Split(relative, string(filepath.Separator))
		require.GreaterOrEqual(t, len(parts), 2,
			"corpus fixture %s must be stored below queue or archive", fixture)
		require.Contains(t, []string{"queue", "archive"}, parts[0],
			"corpus fixture %s must describe an active or archived location", fixture)
		archiveMissingStatus := artifact.Status == models.StatusArchived && artifact.ArchivedStatus == ""
		archivedWithoutStatus = archivedWithoutStatus || archiveMissingStatus

		destination := filepath.Join(storageRoot, parts[0],
			strings.TrimSuffix(filepath.Base(fixture), ext)+".md")
		require.NoError(t, os.MkdirAll(filepath.Dir(destination), 0o755),
			"create corpus destination for %s", fixture)
		require.NoError(t, os.WriteFile(destination, raw, 0o600),
			"materialize corpus fixture %s", fixture)
	}
	require.GreaterOrEqual(t, len(formats), 3,
		"historical artifact corpus must represent at least three distinct suffix formats")
	require.True(t, archivedWithoutStatus,
		"corpus must include an archived record without archived_status")

	ctx := context.Background()
	workspace, err := core.NewWorkspace(ctx, workspaceRoot)
	require.NoError(t, err, "open corpus workspace")
	t.Cleanup(func() {
		require.NoError(t, workspace.Close(), "close corpus workspace")
	})

	indexedCount, err := db.Rehydrate(ctx, storageRoot, workspace.DB)
	require.NoError(t, err, "index historical artifact corpus")
	assert.Equal(t, len(fixtures), indexedCount,
		"every corpus file must be indexed")

	indexed, err := db.QueryItems(ctx, workspace.DB, db.QueryFilters{IncludeArchived: true})
	require.NoError(t, err, "query historical artifact corpus")
	assert.Len(t, indexed, len(fixtures), "indexed artifact count must match corpus file count")

	indexedByID := make(map[string]*models.Artifact, len(indexed))
	for _, artifact := range indexed {
		indexedByID[artifact.ID] = artifact
	}

	sizedArtifact, ok := expected["900.002-T"]
	require.True(t, ok, "corpus must include the sized historical task")
	assert.Equal(t, "M", sizedArtifact.CustomFields["size"],
		"sized corpus fixture must preserve size M")
	assert.Equal(t, "medium", sizedArtifact.CustomFields["complexity"],
		"sized corpus fixture must preserve medium complexity")

	for id, source := range expected {
		actual, ok := indexedByID[id]
		require.True(t, ok, "corpus artifact %s was not indexed", id)
		assert.Equal(t, source.Status, actual.Status, "artifact %s status must survive", id)
	}

	indexedSizedArtifact := indexedByID["900.002-T"]
	assert.Equal(t, "M", indexedSizedArtifact.CustomFields["size"],
		"sized corpus artifact size must survive indexing")
	assert.Equal(t, "medium", indexedSizedArtifact.CustomFields["complexity"],
		"sized corpus artifact complexity must survive indexing")
}

func collectArtifactCorpusFixtures(t *testing.T, root string) []string {
	t.Helper()

	var fixtures []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		fixtures = append(fixtures, path)
		return nil
	})
	require.NoError(t, err, "read historical artifact corpus")
	return fixtures
}
