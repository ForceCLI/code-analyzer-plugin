package engineapi

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bmatcuk/doublestar/v4"
)

var (
	nonDotFoldersToExclude = []string{"node_modules"}
	nonDotFilesToExclude   = []string{"code_analyzer_config.yml", "code_analyzer_config.yaml"}
)

// Workspace is the set of files and folders to analyze, with an optional
// subset of targets.  Engines analyze the targeted files and may read the
// other workspace files to support the analysis.
//
// Files under node_modules folders, files and folders whose names start
// with a dot, and code_analyzer_config.yml files are excluded unless they
// were given explicitly.
type Workspace struct {
	id             string
	rawFiles       []string
	rawTargets     []string
	hasTargets     bool
	ignorePatterns []string

	mu                 sync.Mutex
	cachedRawFiles     []string
	cachedRawTargets   []string
	cachedWorkspace    []string
	cachedTargeted     []string
	rootComputed       bool
	root               string
	rootExists         bool
	cachedIgnoreGlobs  []ignoreGlob
	ignoreGlobsCompile bool
}

// NewWorkspace creates a workspace.  The paths must be absolute and
// exist, and the targets must lie within the files and folders.  targets
// is nil when the whole workspace is targeted.  ignorePatterns are glob
// patterns, relative to the workspace root, of files to leave out of the
// targets.
func NewWorkspace(id string, absFilesAndFolders, absTargets, ignorePatterns []string) *Workspace {
	return &Workspace{
		id:             id,
		rawFiles:       absFilesAndFolders,
		rawTargets:     absTargets,
		hasTargets:     absTargets != nil,
		ignorePatterns: ignorePatterns,
	}
}

// ID returns the identifier of the workspace.
func (w *Workspace) ID() string {
	return w.id
}

// Root returns the longest folder that contains every workspace path, and
// false when there is none, as for paths on two Windows drives.
func (w *Workspace) Root() (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rootLocked()
}

func (w *Workspace) rootLocked() (string, bool) {
	if !w.rootComputed {
		w.root, w.rootExists = LongestCommonParentFolder(w.rawFiles)
		w.rootComputed = true
	}
	return w.root, w.rootExists
}

// RawFilesAndFolders returns the paths the workspace was created with,
// without duplicates and without paths inside another of the paths.
func (w *Workspace) RawFilesAndFolders() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rawFilesLocked()
}

func (w *Workspace) rawFilesLocked() []string {
	if w.cachedRawFiles == nil {
		w.cachedRawFiles = mapStrings(w.removeRedundantPaths(w.rawFiles), removeTrailingPathSep)
	}
	return w.cachedRawFiles
}

// RawTargets returns the targets as RawFilesAndFolders does, and false when
// the workspace has no targets.
func (w *Workspace) RawTargets() ([]string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rawTargetsLocked()
}

func (w *Workspace) rawTargetsLocked() ([]string, bool) {
	if !w.hasTargets {
		return nil, false
	}
	if w.cachedRawTargets == nil {
		w.cachedRawTargets = mapStrings(w.removeRedundantPaths(w.rawTargets), removeTrailingPathSep)
	}
	return w.cachedRawTargets, true
}

// WorkspaceFiles returns every file of the workspace, sorted.  The ignore
// patterns are not applied, so that engines that analyze the whole code
// base see every file.
func (w *Workspace) WorkspaceFiles() ([]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.workspaceFilesLocked()
}

func (w *Workspace) workspaceFilesLocked() ([]string, error) {
	if w.cachedWorkspace == nil {
		all, err := ExpandToListAllFiles(w.rawFilesLocked())
		if err != nil {
			return nil, err
		}
		files := []string{}
		for _, f := range all {
			if !w.shouldExcludeFromWorkspace(f) {
				files = append(files, f)
			}
		}
		w.cachedWorkspace = files
	}
	return w.cachedWorkspace, nil
}

// TargetedFiles returns the files engines analyze, sorted: the files of
// the targets, or of the workspace when there are no targets, without the
// files that match an ignore pattern.
func (w *Workspace) TargetedFiles() ([]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cachedTargeted == nil {
		targets, ok := w.rawTargetsLocked()
		files := []string{}
		if !ok {
			workspaceFiles, err := w.workspaceFilesLocked()
			if err != nil {
				return nil, err
			}
			for _, f := range workspaceFiles {
				if !w.matchesIgnorePattern(f) {
					files = append(files, f)
				}
			}
		} else {
			all, err := ExpandToListAllFiles(targets)
			if err != nil {
				return nil, err
			}
			for _, f := range all {
				if !w.shouldExclude(f) {
					files = append(files, f)
				}
			}
		}
		w.cachedTargeted = files
	}
	return w.cachedTargeted, nil
}

func (w *Workspace) shouldExcludeFromWorkspace(path string) bool {
	return w.isExcludeCandidate(path) && !w.excludeCandidateWasExplicitlyProvided(path)
}

func (w *Workspace) shouldExclude(path string) bool {
	if w.matchesIgnorePattern(path) {
		return true
	}
	return w.isExcludeCandidate(path) && !w.excludeCandidateWasExplicitlyProvided(path)
}

type ignoreGlob struct {
	pattern string
	// matchBase is set for a pattern with no slash, which minimatch's
	// matchBase option matches against the base name of the path.
	matchBase bool
}

// matchesIgnorePattern matches the path relative to the workspace root,
// with forward slashes, against the ignore patterns, as minimatch does with
// the dot and matchBase options.
func (w *Workspace) matchesIgnorePattern(path string) bool {
	if len(w.ignorePatterns) == 0 {
		return false
	}
	if !w.ignoreGlobsCompile {
		for _, pattern := range w.ignorePatterns {
			w.cachedIgnoreGlobs = append(w.cachedIgnoreGlobs, ignoreGlob{pattern: pattern, matchBase: !strings.Contains(pattern, "/")})
		}
		w.ignoreGlobsCompile = true
	}
	relative := w.makeRelativeToWorkspaceRoot(path)
	relative = strings.TrimPrefix(relative, string(filepath.Separator))
	relative = filepath.ToSlash(relative)
	for _, glob := range w.cachedIgnoreGlobs {
		if MatchGlob(glob.pattern, relative, glob.matchBase) {
			return true
		}
	}
	return false
}

// MatchGlob matches a slash-separated path against a glob pattern as
// minimatch does with the dot option.  With matchBase, a pattern without a
// slash is matched against the last element of the path.  As in
// minimatch, a pattern that starts with # matches nothing, and each
// leading ! negates the match.
func MatchGlob(pattern, path string, matchBase bool) bool {
	if strings.HasPrefix(pattern, "#") {
		return false
	}
	negate := false
	for strings.HasPrefix(pattern, "!") {
		negate = !negate
		pattern = pattern[1:]
	}
	return matchGlob(pattern, path, matchBase) != negate
}

func matchGlob(pattern, path string, matchBase bool) bool {
	pattern = strings.TrimPrefix(pattern, "./")
	if matchBase && !strings.Contains(pattern, "/") {
		base := path
		if i := strings.LastIndex(path, "/"); i >= 0 {
			base = path[i+1:]
		}
		ok, _ := doublestar.Match(pattern, base)
		return ok
	}
	ok, _ := doublestar.Match(pattern, path)
	return ok
}

func (w *Workspace) isExcludeCandidate(path string) bool {
	relative := w.makeRelativeToWorkspaceRoot(path)
	if relative == "" {
		return false
	}
	sep := string(filepath.Separator)
	for _, folder := range nonDotFoldersToExclude {
		if strings.Contains(relative, sep+folder+sep) {
			return true
		}
	}
	if contains(nonDotFilesToExclude, filepath.Base(relative)) {
		return true
	}
	return strings.Contains(relative, sep+".")
}

func (w *Workspace) excludeCandidateWasExplicitlyProvided(path string) bool {
	if contains(w.rawFiles, path) || contains(w.rawTargets, path) {
		return true
	}
	parent := filepath.Dir(path)
	if parent != path && w.isExcludeCandidate(parent) {
		return w.excludeCandidateWasExplicitlyProvided(parent)
	}
	return false
}

func (w *Workspace) makeRelativeToWorkspaceRoot(path string) string {
	if root, ok := w.rootLocked(); ok && root != "" {
		if len(path) >= len(root) {
			return path[len(root):]
		}
		return ""
	}
	return path
}

// removeRedundantPaths removes duplicate paths, compared without regard to
// case, and paths inside another of the paths unless they would otherwise
// be excluded.  The result is sorted.
func (w *Workspace) removeRedundantPaths(paths []string) []string {
	sorted := append([]string(nil), paths...)
	sort.SliceStable(sorted, func(i, j int) bool { return len(sorted[i]) < len(sorted[j]) })
	seen := map[string]bool{}
	keys := map[string]bool{}
	result := []string{}
	sep := string(filepath.Separator)
	for _, current := range sorted {
		lower := strings.ToLower(current)
		if seen[lower] {
			continue
		}
		seen[lower] = true
		segments := strings.Split(lower, sep)
		found := false
		for i := 1; i < len(segments); i++ {
			if keys[strings.Join(segments[:i], sep)] {
				found = true
				break
			}
		}
		if !found || w.isExcludeCandidate(current) {
			result = append(result, current)
			keys[lower] = true
		}
	}
	SortStrings(result)
	return result
}

func removeTrailingPathSep(path string) string {
	sep := string(filepath.Separator)
	if len(path) > len(sep) && strings.HasSuffix(path, sep) {
		return path[:len(path)-len(sep)]
	}
	return path
}

func mapStrings(values []string, f func(string) string) []string {
	result := make([]string, len(values))
	for i, v := range values {
		result[i] = f(v)
	}
	return result
}

// ExpandToListAllFiles returns the files among paths and every file inside
// the folders among paths, without duplicates, sorted.
func ExpandToListAllFiles(paths []string) ([]string, error) {
	set := map[string]bool{}
	var visit func(path string) error
	visit = func(path string) error {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			set[path] = true
			return nil
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := visit(filepath.Join(path, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	for _, p := range paths {
		if err := visit(p); err != nil {
			return nil, err
		}
	}
	files := make([]string, 0, len(set))
	for f := range set {
		files = append(files, f)
	}
	SortStrings(files)
	return files, nil
}

// SortStrings sorts as JavaScript's Array.prototype.sort does without a
// compare function: by UTF-16 code units.
func SortStrings(values []string) {
	sort.SliceStable(values, func(i, j int) bool { return CompareUTF16(values[i], values[j]) < 0 })
}

// CompareUTF16 compares two strings by their UTF-16 code units, the order
// JavaScript compares strings in.
func CompareUTF16(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	for i := 0; i < len(ra) && i < len(rb); i++ {
		if ra[i] == rb[i] {
			continue
		}
		ua, ub := utf16Key(ra[i]), utf16Key(rb[i])
		if ua < ub {
			return -1
		}
		if ua > ub {
			return 1
		}
	}
	switch {
	case len(ra) < len(rb):
		return -1
	case len(ra) > len(rb):
		return 1
	}
	return 0
}

// utf16Key returns the first UTF-16 code unit of r, which decides the order
// of two different code points.
func utf16Key(r rune) rune {
	if r >= 0x10000 {
		return 0xD800 + ((r - 0x10000) >> 10)
	}
	return r
}

// LongestCommonParentFolder returns the longest folder that contains every
// path, and false when the paths are empty or have no common folder.
func LongestCommonParentFolder(paths []string) (string, bool) {
	if len(paths) == 0 {
		return "", false
	}
	prefix := longestCommonPrefix(paths)
	if prefix == "" {
		return "", false
	}
	sep := string(filepath.Separator)
	if len(prefix) > 1 && strings.HasSuffix(prefix, sep) {
		return prefix[:len(prefix)-1], true
	}
	if info, err := os.Stat(prefix); err == nil && info.IsDir() && !includesFileStartingWith(prefix, paths) {
		return prefix, true
	}
	return filepath.Dir(prefix), true
}

func longestCommonPrefix(values []string) string {
	shortest := values[0]
	for _, v := range values[1:] {
		if len(v) < len(shortest) {
			shortest = v
		}
	}
	for i := 0; i < len(shortest); i++ {
		for _, v := range values {
			if v[i] != shortest[i] {
				return shortest[:i]
			}
		}
	}
	return shortest
}

func includesFileStartingWith(prefix string, paths []string) bool {
	for _, p := range paths {
		if strings.HasPrefix(p, prefix) && len(p) > len(prefix) && p[len(prefix)] != filepath.Separator {
			return true
		}
	}
	return false
}

// Indent puts indentation at the start of value and after each newline.
func Indent(value, indentation string) string {
	return indentation + strings.ReplaceAll(value, "\n", "\n"+indentation)
}

// Clock returns the current time.  Tests replace it with a fixed time.
type Clock interface {
	Now() time.Time
}

// RealClock is the system clock.
type RealClock struct{}

// Now returns the current local time.
func (RealClock) Now() time.Time { return time.Now() }

// FixedClock always returns the same time.
type FixedClock struct{ Time time.Time }

// Now returns the fixed time.
func (c FixedClock) Now() time.Time { return c.Time }

// FormatDateTime formats the time as year_month_day_hours_minutes_seconds_milliseconds
// in local time, the form code analyzer uses in file names.
func FormatDateTime(clock Clock) string {
	t := clock.Now()
	return fmt.Sprintf("%s_%03d", t.Format("2006_01_02_15_04_05"), t.Nanosecond()/1e6)
}
