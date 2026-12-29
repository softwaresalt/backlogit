package db

import (
	"path/filepath"
	"strings"

	"github.com/softwaresalt/backlogit/internal/config"
)

// ClassifyArtifactFile reports whether a workspace-relative Markdown path is an
// artifact candidate. Queue and archive are always included; registry routes are
// included recursively. Templates, reports and the legacy stash are excluded.
// A nil registry uses the default routing rules.
func ClassifyArtifactFile(path string, registry *config.RegistryConfig) bool {
	path = strings.ReplaceAll(path, `\`, "/")
	if path == "" || strings.Contains(path, ":") || !filepath.IsLocal(filepath.FromSlash(path)) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == ".." {
			return false
		}
	}
	path = filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
	if !strings.HasSuffix(path, ".md") || artifactFileExcluded(path) {
		return false
	}
	if artifactPathWithin(path, "queue") || artifactPathWithin(path, "archive") {
		return true
	}
	if registry == nil {
		registry = config.DefaultRegistry()
	}
	for _, rule := range registry.Directories {
		if artifactPathWithin(path, rule.Path) {
			return true
		}
	}
	return false
}

func artifactPathWithin(path, dir string) bool {
	dir = strings.ReplaceAll(dir, `\`, "/")
	if dir == "" || strings.Contains(dir, ":") || !filepath.IsLocal(filepath.FromSlash(dir)) {
		return false
	}
	for _, part := range strings.Split(dir, "/") {
		if part == ".." {
			return false
		}
	}
	dir = filepath.ToSlash(filepath.Clean(filepath.FromSlash(dir)))
	return dir == "." || strings.HasPrefix(path, dir+"/")
}

func artifactFileExcluded(path string) bool {
	parts := strings.Split(path, "/")
	if strings.EqualFold(parts[len(parts)-1], ".stash.md") {
		return true
	}
	for _, part := range parts[:len(parts)-1] {
		switch strings.ToLower(part) {
		case "templates", "reconcile", "reports":
			return true
		}
	}
	return false
}
