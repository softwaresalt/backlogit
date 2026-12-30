package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"
	"time"

	blErrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

// mergeSyncFallbackThreshold is the maximum number of changed files before
// MergeSync falls back to a full Rehydrate. Matches the plan specification.
const mergeSyncFallbackThreshold = 50

var syncLog = slog.With("component", "merge_sync")

// SyncEntry records a single artifact touched by a MergeSync operation,
// pairing the artifact ID with its workspace-relative file path.
type SyncEntry struct {
	// ID is the backlogit artifact ID (e.g., "037-F").
	ID string `json:"id"`
	// Path is the workspace-relative file path (e.g., "queue/037-F.md").
	Path string `json:"path"`
}

// MergeSyncResult describes the complete outcome of a MergeSync call.
type MergeSyncResult struct {
	// Added holds artifacts indexed for the first time by this sync.
	Added []SyncEntry `json:"added"`
	// Changed holds artifacts whose index entry was updated.
	Changed []SyncEntry `json:"changed"`
	// Deleted holds artifacts removed from the index because their file was deleted.
	Deleted []SyncEntry `json:"deleted"`
	// Relocated holds artifacts whose file path changed (same ID, new path).
	Relocated []SyncEntry `json:"relocated"`
	// StashRefreshed reports whether the stash table was fully rebuilt
	// because stash.jsonl appeared in the diff.
	StashRefreshed bool `json:"stash_refreshed"`
	// LogsRefreshed reports whether the item_log_entries table was fully
	// rebuilt because one or more logs/*.jsonl files appeared in the diff.
	LogsRefreshed bool `json:"logs_refreshed"`
	// FallbackUsed reports that the incremental path was skipped and a full
	// Rehydrate was performed instead.
	FallbackUsed bool `json:"fallback_used"`
	// DryRun reports that the call was made with dryRun=true, meaning no DB
	// changes were applied.
	DryRun bool `json:"dry_run"`
	// FallbackReason explains why the fallback was triggered when FallbackUsed is true.
	FallbackReason string `json:"fallback_reason,omitempty"`
	// Skipped holds workspace-relative paths of unparseable artifact candidates.
	Skipped []string `json:"skipped"`
	// SkippedCount is the number of unparseable artifact candidates.
	SkippedCount int `json:"skipped_count"`
}

// MergeSync performs an incremental sync of the .backlogit workspace cache.
//
// The call sequence is:
//  1. Build a current manifest from the filesystem.
//  2. Compute a diff against the provided manifest snapshot.
//  3. If ShouldFallback returns true, delegate to Rehydrate and return with
//     FallbackUsed: true.
//  4. If dryRun is true, return the diff result without modifying the database.
//  5. Apply targeted upserts for added and changed artifacts, deletes for removed
//     artifacts, and upserts for relocated artifacts within a RetryWrite-wrapped
//     transaction.
//  6. When stash.jsonl appears in the diff, run rehydrateStash.
//  7. When any logs/*.jsonl file appears in the diff, run rehydrateItemLogs.
//
// Returns the sync result, the updated manifest (suitable for storage in the
// caller's in-memory cache), and any error.
func MergeSync(
	ctx context.Context,
	workspacePath string,
	database *sql.DB,
	manifest map[string]FileEntry,
	dryRun bool,
) (MergeSyncResult, map[string]FileEntry, error) {
	log := syncLog.With("workspace", workspacePath)

	var result MergeSyncResult
	result.DryRun = dryRun
	result.Skipped = []string{}

	// Step 1: Build current manifest from the filesystem.
	current, err := BuildManifest(workspacePath)
	if err != nil {
		return result, manifest, fmt.Errorf("merge sync: build manifest: %w", err)
	}

	// Step 2: Compute diff against the prior manifest.
	diff := ComputeDiff(manifest, current)

	// Step 3: Fall back to full rehydrate when the delta exceeds the threshold.
	fallback, reason := ShouldFallback(diff, len(manifest), mergeSyncFallbackThreshold)
	if fallback && !dryRun {
		log.Info("falling back to full rehydrate", "reason", reason)
		_, skipped, rehydrateErr := RehydrateWithSkipped(ctx, workspacePath, database)
		if rehydrateErr != nil {
			return result, manifest, fmt.Errorf("merge sync: fallback rehydrate: %w", rehydrateErr)
		}
		newManifest, manifestErr := BuildManifest(workspacePath)
		if manifestErr != nil {
			return result, manifest, fmt.Errorf("merge sync: build manifest after rehydration: %w", manifestErr)
		}
		result.Skipped = skipped
		result.SkippedCount = len(skipped)
		result.FallbackUsed = true
		result.FallbackReason = reason
		return result, newManifest, nil
	}

	result.Skipped, err = SkippedArtifactPaths(workspacePath)
	if err != nil {
		return result, manifest, fmt.Errorf("merge sync: skipped artifact paths: %w", err)
	}
	result.SkippedCount = len(result.Skipped)
	removedArtifacts := artifactRemovals(diff, manifest, current, result.Skipped)

	// A dry-run fallback reports the diff without clearing or repopulating the database.
	if fallback {
		result.FallbackUsed = true
		result.FallbackReason = reason
		result.Added = artifactSyncEntries(diff.Added)
		result.Changed = artifactSyncEntries(diff.Changed)
		result.Deleted = artifactSyncEntries(removedArtifacts)
		result.Relocated = relocationSyncEntries(diff.Relocated)
		return result, current, nil
	}

	// Step 4: Dry run — report the diff without writing to the database.
	if dryRun {
		result.Added = artifactSyncEntries(diff.Added)
		result.Changed = artifactSyncEntries(diff.Changed)
		result.Deleted = artifactSyncEntries(removedArtifacts)
		result.Relocated = relocationSyncEntries(diff.Relocated)
		return result, current, nil
	}

	// Step 5: Apply targeted upserts (added, changed, relocated).
	var upsertTargets []FileEntry
	upsertTargets = append(upsertTargets, diff.Added...)
	upsertTargets = append(upsertTargets, diff.Changed...)
	for _, r := range diff.Relocated {
		upsertTargets = append(upsertTargets, r.Entry)
	}
	alreadyTargeted := make(map[string]bool, len(upsertTargets))
	for _, entry := range upsertTargets {
		alreadyTargeted[entry.RelPath] = true
	}
	for _, entry := range survivingArtifactSources(diff, manifest, current, result.Skipped) {
		if !alreadyTargeted[entry.RelPath] {
			upsertTargets = append(upsertTargets, entry)
		}
	}
	sort.Slice(upsertTargets, func(i, j int) bool {
		return artifactPathWalkLess(upsertTargets[i].RelPath, upsertTargets[j].RelPath)
	})

	// failedPaths accumulates RelPath values for artifacts that failed to parse
	// or upsert. After the transaction, their prior manifest entries are restored
	// so they remain visible in the next diff and will be retried.
	var failedPaths []string
	if len(upsertTargets) > 0 {
		if err := RetryWrite(ctx, func() error {
			failedPaths = nil // reset on each retry attempt
			tx, txErr := database.BeginTx(ctx, nil)
			if txErr != nil {
				return fmt.Errorf("begin upsert transaction: %w", txErr)
			}
			defer tx.Rollback() //nolint:errcheck

			for _, entry := range upsertTargets {
				if entry.Kind != FileKindArtifact || entry.ItemID == "" {
					continue
				}
				absPath := filepath.Join(workspacePath, filepath.FromSlash(entry.RelPath))
				artifact, parseErr := parseMarkdownArtifact(absPath)
				if parseErr != nil {
					log.Warn("skipping artifact: parse error", "path", entry.RelPath, "error", parseErr)
					failedPaths = append(failedPaths, entry.RelPath)
					continue
				}
				if upsertErr := UpsertItemTx(ctx, tx, artifact); upsertErr != nil {
					log.Warn("skipping artifact: upsert error", "id", artifact.ID, "error", upsertErr)
					failedPaths = append(failedPaths, entry.RelPath)
					continue
				}

				// Mirror the full rehydration logic: update derived hierarchy
				// fields and refresh dep/link edges for the changed artifact so
				// the incremental path stays in sync with what a full Rehydrate
				// would produce.
				if artifact.Level == 0 && isHierarchicalID(artifact.ID) {
					level := strings.Count(artifact.ID, ".") + 1
					hierarchyPath := hierarchyPathFromID(artifact.ID)
					if _, execErr := tx.ExecContext(ctx,
						`UPDATE items SET level = ?, hierarchy_path = ? WHERE id = ?`,
						level, hierarchyPath, artifact.ID,
					); execErr != nil {
						log.Warn("failed to set level/hierarchy_path", "id", artifact.ID, "error", execErr)
					}
				}

				// Refresh dependency edges: delete stale rows then re-insert.
				if _, delErr := tx.ExecContext(ctx, `DELETE FROM item_deps WHERE item_id = ?`, artifact.ID); delErr != nil {
					log.Warn("failed to clear deps", "id", artifact.ID, "error", delErr)
				}
				for _, dep := range artifact.Dependencies {
					if dep.ID == "" {
						continue
					}
					depType := dep.Type
					if depType == "" {
						depType = "blocks"
					}
					if depErr := upsertDependencyTx(ctx, tx, artifact.ID, dep.ID, depType); depErr != nil {
						log.Warn("failed to upsert dependency", "item_id", artifact.ID, "dep_id", dep.ID, "error", depErr)
					}
				}

				// Refresh link edges: delete stale rows then re-insert.
				if _, delErr := tx.ExecContext(ctx, `DELETE FROM item_links WHERE source_id = ?`, artifact.ID); delErr != nil {
					log.Warn("failed to clear links", "id", artifact.ID, "error", delErr)
				}
				for _, link := range artifact.Links {
					if strings.TrimSpace(link.TargetID) == "" || strings.TrimSpace(link.LinkType) == "" {
						continue
					}
					if !isValidLinkType(link.LinkType) {
						log.Warn("merge_sync: skipping invalid link_type",
							"source_id", artifact.ID, "target_id", link.TargetID, "link_type", link.LinkType)
						continue
					}
					if _, execErr := tx.ExecContext(ctx,
						`INSERT OR IGNORE INTO item_links (source_id, target_id, link_type) VALUES (?, ?, ?)`,
						artifact.ID, link.TargetID, link.LinkType,
					); execErr != nil {
						log.Warn("failed to upsert link", "source_id", artifact.ID, "target_id", link.TargetID, "link_type", link.LinkType, "error", execErr)
					}
				}
			}

			return tx.Commit()
		}); err != nil {
			return result, manifest, fmt.Errorf("merge sync: upsert batch: %w", err)
		}

		// Restore prior manifest entries for artifacts that could not be
		// indexed. This keeps them in the diff on the next MergeSync call so
		// they are automatically retried.
		for _, relPath := range failedPaths {
			if old, ok := manifest[relPath]; ok {
				current[relPath] = old
			} else {
				delete(current, relPath)
			}
		}
	}

	// Delete removed artifacts (one cascade transaction per item to reuse existing tested logic).
	// Only successfully deleted entries (or already-absent ones) advance the manifest and appear
	// in result.Deleted. Failed deletes restore the prior manifest entry so the deletion is
	// retried on the next MergeSync call.
	var successfulDeletes []FileEntry
	for _, entry := range removedArtifacts {
		if delErr := DeleteItemCascade(ctx, database, entry.ItemID); delErr != nil {
			// Tolerate ErrNotFound — item may already be absent from the index.
			if !errors.Is(delErr, blErrors.ErrNotFound) {
				log.Warn("failed to cascade-delete artifact", "id", entry.ItemID, "error", delErr)
				// Restore the prior manifest entry so the deletion is retried next call.
				if old, ok := manifest[entry.RelPath]; ok {
					current[entry.RelPath] = old
				}
				continue
			}
		}
		successfulDeletes = append(successfulDeletes, entry)
	}

	// Populate result with artifact-level sync entries.
	result.Added = artifactSyncEntries(diff.Added)
	result.Changed = artifactSyncEntries(diff.Changed)
	result.Deleted = artifactSyncEntries(successfulDeletes)
	result.Relocated = relocationSyncEntries(diff.Relocated)

	// Step 6: Refresh stash when stash.jsonl appears in the diff.
	if diffContainsKind(diff, FileKindStash) {
		harvestedStash := make(map[string]StashRecord)
		if _, stashErr := rehydrateStash(ctx, workspacePath, database, harvestedStash); stashErr != nil {
			log.Warn("stash refresh failed after merge sync", "error", stashErr)
		} else {
			result.StashRefreshed = true
		}
	}

	// Step 6b: React to provenance_corrections.jsonl changes in the diff.
	// - When the file is added or changed: apply targeted correction overrides so
	//   only the corrected stash_links rows are updated (avoids clearing unrelated rows).
	// - When the file is deleted: do a full stash rehydration to rebuild stash_links
	//   without any correction overrides (the deleted file must no longer affect the cache).
	// Step 6b runs unconditionally: rehydrateStash in Step 6 calls applyProvenanceCorrections
	// internally, but correction failures there only log a warning without propagating.
	// Keeping Step 6b independent ensures corrections are retried even after Step 6 ran.
	if diffContainsKind(diff, FileKindProvenanceCorrections) {
		correctionsDeleted := diffDeletedKind(diff, FileKindProvenanceCorrections)
		if correctionsDeleted {
			// Full rehydration needed to clear correction overrides from deleted file.
			// Rebuild the harvested map from the DB so unrelated stash_links are
			// preserved (passing an empty map would clear all stash_links). Abort
			// if the DB query fails to prevent erasing valid provenance.
			correctionsRelPath := filepath.ToSlash(filepath.Join("archive", "provenance_corrections.jsonl"))
			harvestedStash, harvestedErr := harvestedStashFromDB(ctx, database)
			if harvestedErr != nil {
				log.Warn("provenance correction deletion: failed to build harvested map; skipping rebuild to preserve stash_links", "error", harvestedErr)
				// Restore old manifest entry so next MergeSync still sees the deletion.
				if oldEntry, ok := manifest[correctionsRelPath]; ok {
					current[correctionsRelPath] = oldEntry
				}
			} else if _, stashErr := rehydrateStash(ctx, workspacePath, database, harvestedStash); stashErr != nil {
				log.Warn("stash refresh failed after provenance corrections deletion", "error", stashErr)
				// Restore old manifest entry so next MergeSync retries the rebuild.
				if oldEntry, ok := manifest[correctionsRelPath]; ok {
					current[correctionsRelPath] = oldEntry
				}
			} else {
				result.StashRefreshed = true
			}
		} else {
			correctionsPath := filepath.Join(workspacePath, "archive", "provenance_corrections.jsonl")
			if corrErr := applyProvenanceCorrections(ctx, database, correctionsPath); corrErr != nil {
				log.Warn("provenance correction refresh failed after merge sync", "error", corrErr)
				// Restore the old manifest entry for provenance_corrections.jsonl so the
				// next MergeSync call sees the file as still-changed and retries the
				// application rather than treating it as already-processed.
				correctionsRelPath := filepath.ToSlash(filepath.Join("archive", "provenance_corrections.jsonl"))
				if oldEntry, ok := manifest[correctionsRelPath]; ok {
					current[correctionsRelPath] = oldEntry
				} else {
					delete(current, correctionsRelPath)
				}
			} else {
				result.StashRefreshed = true
			}
		}
	}

	// Step 7: Refresh item logs when any logs/*.jsonl appears in the diff.
	if diffContainsKind(diff, FileKindLog) {
		if _, logErr := rehydrateItemLogs(ctx, workspacePath, database); logErr != nil {
			log.Warn("log refresh failed after merge sync", "error", logErr)
		} else {
			result.LogsRefreshed = true
		}
	}

	return result, current, nil
}

// survivingArtifactSources refreshes the last valid current source for an ID
// whose sources changed. Full rehydration walks paths in filepath.WalkDir order,
// so the last valid source is the indexed winner, even when it is unchanged.
func survivingArtifactSources(diff DiffResult, manifest, current map[string]FileEntry, skipped []string) []FileEntry {
	skippedPaths := make(map[string]bool, len(skipped))
	for _, path := range skipped {
		skippedPaths[path] = true
	}
	affected := make(map[string]bool)
	addCurrent := func(entry FileEntry) {
		if entry.Kind == FileKindArtifact && entry.ItemID != "" && !skippedPaths[entry.RelPath] {
			affected[entry.ItemID] = true
		}
	}
	for _, entry := range diff.Added {
		addCurrent(entry)
	}
	for _, old := range diff.Deleted {
		if old.Kind == FileKindArtifact && old.ItemID != "" {
			affected[old.ItemID] = true
		}
	}
	for _, relocation := range diff.Relocated {
		if relocation.ItemID != "" {
			affected[relocation.ItemID] = true
		}
	}
	for _, entry := range diff.Changed {
		addCurrent(entry)
		old, ok := manifest[entry.RelPath]
		if ok && old.Kind == FileKindArtifact && old.ItemID != "" &&
			(entry.Kind != FileKindArtifact || entry.ItemID != old.ItemID) {
			affected[old.ItemID] = true
		}
	}
	winners := make(map[string]FileEntry)
	for _, entry := range current {
		if !affected[entry.ItemID] || entry.Kind != FileKindArtifact || skippedPaths[entry.RelPath] {
			continue
		}
		if winner, ok := winners[entry.ItemID]; !ok || artifactPathWalkLess(winner.RelPath, entry.RelPath) {
			winners[entry.ItemID] = entry
		}
	}
	var sources []FileEntry
	for _, entry := range winners {
		sources = append(sources, entry)
	}
	return sources
}

// artifactPathWalkLess compares workspace-relative paths in filepath.WalkDir
// order: sibling names are lexical, and a directory's subtree precedes its next
// sibling. Comparing whole paths would order queue/a.md before queue/a/x.md.
func artifactPathWalkLess(left, right string) bool {
	leftParts := strings.Split(filepath.ToSlash(left), "/")
	rightParts := strings.Split(filepath.ToSlash(right), "/")
	for i := 0; i < len(leftParts) && i < len(rightParts); i++ {
		if leftParts[i] != rightParts[i] {
			return leftParts[i] < rightParts[i]
		}
	}
	return len(leftParts) < len(rightParts)
}

// artifactRemovals includes old artifact IDs lost to routing or frontmatter
// transitions as well as physically deleted artifacts. An ID still claimed by
// another successfully validated current artifact must not be removed from the shared index.
func artifactRemovals(diff DiffResult, manifest, current map[string]FileEntry, skipped []string) []FileEntry {
	var removals []FileEntry
	skippedPaths := make(map[string]bool, len(skipped))
	for _, path := range skipped {
		skippedPaths[path] = true
	}
	currentIDs := make(map[string]bool)
	for _, entry := range current {
		if entry.Kind == FileKindArtifact && entry.ItemID != "" && !skippedPaths[entry.RelPath] {
			currentIDs[entry.ItemID] = true
		}
	}
	add := func(entry FileEntry) {
		if entry.Kind == FileKindArtifact && entry.ItemID != "" && !currentIDs[entry.ItemID] {
			removals = append(removals, entry)
			currentIDs[entry.ItemID] = true
		}
	}
	for _, entry := range diff.Deleted {
		add(entry)
	}
	for _, entry := range diff.Changed {
		if previous, ok := manifest[entry.RelPath]; ok && (entry.Kind != FileKindArtifact || entry.ItemID != previous.ItemID) {
			add(previous)
		}
	}
	return removals
}

// artifactSyncEntries converts a slice of FileEntry values to SyncEntry values,
// filtering out entries without an ItemID (non-artifact files).
func artifactSyncEntries(entries []FileEntry) []SyncEntry {
	out := make([]SyncEntry, 0, len(entries))
	for _, e := range entries {
		if e.Kind != FileKindArtifact || e.ItemID == "" {
			continue
		}
		out = append(out, SyncEntry{ID: e.ItemID, Path: e.RelPath})
	}
	return out
}

// relocationSyncEntries converts a slice of RelocationEntry values to SyncEntry values.
func relocationSyncEntries(relocations []RelocationEntry) []SyncEntry {
	out := make([]SyncEntry, 0, len(relocations))
	for _, r := range relocations {
		out = append(out, SyncEntry{ID: r.ItemID, Path: r.NewPath})
	}
	return out
}

// harvestedStashFromDB queries the items table for all artifacts that carry a
// source_stash_id custom field and returns them as a StashRecord map keyed by
// stash ID. It uses stashRecordFromArtifact to ensure the same field extraction
// logic (kind, text, source path, deliberation, priority, updated_at) as the
// full workspace-walk rehydration path.
// Returns an error if the query, scan, JSON parse, or rows.Err fails so that
// callers can abort any destructive rebuild when the input map is incomplete.
func harvestedStashFromDB(ctx context.Context, database *sql.DB) (map[string]StashRecord, error) {
	// ORDER BY id ASC ensures deterministic first-wins semantics when multiple
	// artifacts share the same source_stash_id (e.g. after provenance correction).
	// The earliest (lowest-ID) artifact is treated as the baseline harvest target,
	// matching the historical harvest relationship before any correction was applied.
	const q = `SELECT id, custom_fields, updated_at FROM items WHERE custom_fields IS NOT NULL AND custom_fields != '{}' AND custom_fields != '' ORDER BY id ASC`
	rows, err := database.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("harvestedStashFromDB query: %w", err)
	}
	defer func() { _ = rows.Close() }()

	result := make(map[string]StashRecord)
	for rows.Next() {
		var itemID, updatedAtStr string
		var cfRaw []byte
		if scanErr := rows.Scan(&itemID, &cfRaw, &updatedAtStr); scanErr != nil {
			return nil, fmt.Errorf("harvestedStashFromDB scan: %w", scanErr)
		}
		var cf map[string]any
		if jsonErr := json.Unmarshal(cfRaw, &cf); jsonErr != nil {
			return nil, fmt.Errorf("harvestedStashFromDB unmarshal custom_fields for %s: %w", itemID, jsonErr)
		}
		updatedAt, tsErr := time.Parse(time.RFC3339Nano, updatedAtStr)
		if tsErr != nil {
			// Fall back to RFC3339 (without nanoseconds) before giving up.
			updatedAt, tsErr = time.Parse(time.RFC3339, updatedAtStr)
		}
		if tsErr != nil {
			// A malformed timestamp would produce a zero-time artifact feeding into
			// a destructive rebuild; skip this item and let the caller handle a
			// possibly-incomplete map.
			return nil, fmt.Errorf("harvestedStashFromDB: malformed updated_at for item %s: %w", itemID, tsErr)
		}
		// Build a minimal Artifact so stashRecordFromArtifact can apply its full
		// field extraction (kind, text, source path, deliberation ID, priority).
		a := &models.Artifact{
			ID:           itemID,
			CustomFields: cf,
			UpdatedAt:    updatedAt,
		}
		if record, ok := stashRecordFromArtifact(a); ok {
			// First-wins: keep the earliest artifact for each stash_id.
			if _, dup := result[record.ID]; !dup {
				result[record.ID] = record
			}
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("harvestedStashFromDB rows: %w", rowsErr)
	}
	return result, nil
}

// diffDeletedKind reports whether a file of the given kind was deleted in the diff.
func diffDeletedKind(diff DiffResult, kind FileKind) bool {
	for _, e := range diff.Deleted {
		if e.Kind == kind {
			return true
		}
	}
	return false
}

// diffContainsKind reports whether any entry in the diff has the given FileKind.
func diffContainsKind(diff DiffResult, kind FileKind) bool {
	for _, e := range diff.Added {
		if e.Kind == kind {
			return true
		}
	}
	for _, e := range diff.Changed {
		if e.Kind == kind {
			return true
		}
	}
	for _, e := range diff.Deleted {
		if e.Kind == kind {
			return true
		}
	}
	for _, r := range diff.Relocated {
		if r.Entry.Kind == kind {
			return true
		}
	}
	return false
}
