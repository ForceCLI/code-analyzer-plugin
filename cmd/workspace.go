package cmd

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/ForceCLI/code-analyzer-plugin/core"
)

var globCharacters = regexp.MustCompile(`[*?]`)

// createWorkspace expands the glob patterns among the workspace and target
// paths and creates the workspace.  A path with "!" is refused.
func createWorkspace(ctx context.Context, analyzer *core.CodeAnalyzer, workspacePaths, targetPaths []string) (core.Workspace, error) {
	processedWorkspace, err := processPaths(workspacePaths, "Workspace")
	if err != nil {
		return nil, err
	}
	var processedTargets []string
	if targetPaths != nil {
		if processedTargets, err = processPaths(targetPaths, "Target"); err != nil {
			return nil, err
		}
		if processedTargets == nil {
			processedTargets = []string{}
		}
	}
	return analyzer.CreateWorkspace(ctx, processedWorkspace, processedTargets)
}

func processPaths(rawPaths []string, pathType string) ([]string, error) {
	var processed []string
	for _, rawPath := range rawPaths {
		switch {
		case strings.Contains(rawPath, "!"):
			return nil, newPlainError(getMessage(bundleWorkspaceUtil, "error.negative-globs-unsupported", pathType, rawPath))
		case globCharacters.MatchString(rawPath):
			normalized := strings.ReplaceAll(rawPath, "\\", "/")
			processed = append(processed, expandGlob(normalized)...)
		default:
			processed = append(processed, rawPath)
		}
	}
	return processed, nil
}

// expandGlob returns the files that match a glob pattern, as fast-glob does
// with its default options: files only, and a name that starts with a dot
// is matched by a wildcard only when that part of the pattern starts with a
// dot.  Relative patterns give paths relative to the current directory.
func expandGlob(pattern string) []string {
	absolute := strings.HasPrefix(pattern, "/") || filepath.IsAbs(pattern)
	segments := strings.Split(pattern, "/")
	start := "."
	if absolute {
		if filepath.VolumeName(pattern) != "" {
			start = segments[0] + "/"
		} else {
			start = "/"
		}
		segments = segments[1:]
	}
	var cleaned []string
	for i, segment := range segments {
		if segment == "" || (segment == "." && i < len(segments)-1) {
			continue
		}
		cleaned = append(cleaned, segment)
	}
	matches := map[string]bool{}
	var walk func(dir string, rest []string)
	walk = func(dir string, rest []string) {
		if len(rest) == 0 {
			return
		}
		segment := rest[0]
		last := len(rest) == 1
		if segment == "**" {
			walk(dir, rest[1:])
			entries, err := os.ReadDir(dir)
			if err != nil {
				return
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), ".") || !isDirectory(filepath.Join(dir, entry.Name())) {
					continue
				}
				walk(filepath.Join(dir, entry.Name()), rest)
			}
			return
		}
		if !globCharacters.MatchString(segment) && !strings.ContainsAny(segment, "[{") {
			path := filepath.Join(dir, segment)
			info, err := os.Stat(path)
			if err != nil {
				return
			}
			if last {
				if !info.IsDir() {
					matches[path] = true
				}
				return
			}
			if info.IsDir() {
				walk(path, rest[1:])
			}
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") && !strings.HasPrefix(segment, ".") {
				continue
			}
			if ok, _ := doublestar.Match(segment, name); !ok {
				continue
			}
			path := filepath.Join(dir, name)
			if last {
				if !isDirectory(path) {
					matches[path] = true
				}
			} else if isDirectory(path) {
				walk(path, rest[1:])
			}
		}
	}
	walk(start, cleaned)
	result := make([]string, 0, len(matches))
	for path := range matches {
		if !absolute {
			path = strings.TrimPrefix(path, "./")
		}
		result = append(result, filepath.ToSlash(path))
	}
	sort.Strings(result)
	return result
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
