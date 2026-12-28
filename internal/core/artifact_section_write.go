package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/softwaresalt/backlogit/internal/atomicfile"
	"github.com/softwaresalt/backlogit/internal/db"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/mdfront"
	"github.com/softwaresalt/backlogit/internal/models"
	"github.com/softwaresalt/backlogit/internal/parser"
)

// artifactSectionWriteFn is the atomic-write seam for section rewrites and
// their rollback. Tests may replace it to classify post-rename outcomes.
var artifactSectionWriteFn = atomicfile.WriteFileAtomicWithOptions

// WriteArtifactSections replaces or appends named Markdown sections on an
// artifact. The mutation is serialized by the stable artifact lock, refuses an
// invalid or unsupported artifact schema before writing, stamps the supported
// schema, and replaces the file atomically.
func WriteArtifactSections(
	ctx context.Context,
	ws *Workspace,
	artifactID string,
	sections map[string]string,
) (*models.Artifact, error) {
	if ws == nil {
		return nil, fmt.Errorf("write artifact sections: workspace is required")
	}
	if artifactID == "" {
		return nil, fmt.Errorf("write artifact sections: artifact ID is required")
	}

	sectionNames := make([]string, 0, len(sections))
	for name := range sections {
		if err := parser.ValidateSectionName(name); err != nil {
			return nil, fmt.Errorf("write artifact sections: validate section name %q: %w", name, err)
		}
		sectionNames = append(sectionNames, name)
	}
	sort.Strings(sectionNames)

	unlock, err := lockArtifactMutation(ctx, ws, artifactID)
	if err != nil {
		if errors.Is(err, ErrTaskBusy) {
			return nil, err
		}
		return nil, fmt.Errorf("write artifact sections %s: lock artifact: %w", artifactID, err)
	}
	defer func() {
		_ = unlock()
	}()

	path, err := FindArtifactPath(ctx, ws, artifactID)
	if err != nil {
		return nil, fmt.Errorf("write artifact sections %s: find artifact: %w", artifactID, err)
	}
	ioPath, err := resolveContainedArtifactPath(ws, path)
	if err != nil {
		return nil, fmt.Errorf("write artifact sections %s: resolve path: %w", artifactID, err)
	}
	raw, err := os.ReadFile(ioPath)
	if err != nil {
		return nil, fmt.Errorf("write artifact sections %s: read artifact: %w", artifactID, err)
	}
	document, err := mdfront.Decode(raw)
	if err != nil {
		return nil, fmt.Errorf("write artifact sections %s: decode artifact: %w", artifactID, err)
	}
	if !document.HasFrontmatter {
		return nil, fmt.Errorf("write artifact sections %s: artifact has no frontmatter", artifactID)
	}
	if err := stampArtifactSchema(document.Frontmatter); err != nil {
		return nil, fmt.Errorf("write artifact sections %s: %w", artifactID, err)
	}

	body := string(document.Body)
	for _, name := range sectionNames {
		updated, writeErr := parser.WriteSection(body, name, sections[name])
		if writeErr == nil {
			body = updated
			continue
		}
		if !errors.Is(writeErr, parser.ErrSectionNotFound) {
			return nil, fmt.Errorf("write artifact sections %s: write section %q: %w", artifactID, name, writeErr)
		}
		body += "\n\n<!-- BEGIN:" + name + " -->\n" + sections[name] + "\n<!-- END:" + name + " -->"
	}
	document.Body = []byte(body)
	document.Frontmatter["updated_at"] = models.NowUTC()

	encoded, err := document.Encode()
	if err != nil {
		return nil, fmt.Errorf("write artifact sections %s: encode artifact: %w", artifactID, err)
	}
	if err := artifactSectionWriteFn(
		ioPath,
		encoded,
		atomicfile.Options{DurableWrites: WorkspaceDurableWrites(ws)},
	); err != nil {
		return nil, fmt.Errorf("write artifact sections %s: atomic write: %w", artifactID, err)
	}

	artifact, err := models.ArtifactFromFrontmatter(document.Frontmatter, body)
	if err != nil {
		writeErr := fmt.Errorf("write artifact sections %s: reconstruct artifact: %w", artifactID, err)
		return nil, rollbackArtifactSectionWrite(ws, ioPath, raw, writeErr)
	}
	if ws.DB != nil {
		if err := db.UpsertItem(ctx, ws.DB, artifact); err != nil {
			writeErr := fmt.Errorf("write artifact sections %s: upsert artifact: %w", artifactID, err)
			return nil, rollbackArtifactSectionWrite(ws, ioPath, raw, writeErr)
		}
	}
	return artifact, nil
}

func rollbackArtifactSectionWrite(ws *Workspace, path string, raw []byte, cause error) error {
	rollbackErr := artifactSectionWriteFn(
		path,
		raw,
		atomicfile.Options{DurableWrites: WorkspaceDurableWrites(ws)},
	)
	if rollbackErr == nil {
		return cause
	}
	return errors.Join(
		blerrors.ErrWriteIndeterminate,
		cause,
		fmt.Errorf("restore artifact after section write failure: %w", rollbackErr),
	)
}
