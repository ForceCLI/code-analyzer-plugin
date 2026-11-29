package engineapi

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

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
	// explicitFolders holds, for folders that are exclude candidates,
	// whether the folder or an enclosing candidate was given explicitly.
	explicitFolders map[string]bool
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
		all, err := expandFiles(w.rawFilesLocked(), w.folderIsLeftOut)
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
			all, err := expandFiles(targets, w.folderIsLeftOut)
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

// folderIsLeftOut reports whether every file in the folder is excluded from
// the workspace, so that listing the files does not need to enter it: the
// folder is a node_modules folder or a dot folder, or lies in one, and no
// workspace path or target is the folder, an enclosing excluded folder, or
// inside the folder.  Upstream lists these files and then leaves them out,
// so a broken symbolic link in such a folder fails upstream's listing and
// not this one.  The caller holds w.mu.
func (w *Workspace) folderIsLeftOut(folder string) bool {
	// A file directly in the folder is excluded exactly when every file in
	// the folder is: the folder's own part of the path decides, and the
	// name "x" matches no excluded file name.
	probe := filepath.Join(folder, "x")
	if !w.shouldExcludeFromWorkspace(probe) {
		return false
	}
	inside := folder + string(filepath.Separator)
	for _, paths := range [][]string{w.rawFiles, w.rawTargets} {
		for _, p := range paths {
			if strings.HasPrefix(p, inside) {
				return false
			}
		}
	}
	return true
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
	if parent == path || !w.isExcludeCandidate(parent) {
		return false
	}
	// Many files share a parent folder, so the answer for each folder is
	// kept.  The caller holds w.mu.
	if provided, ok := w.explicitFolders[parent]; ok {
		return provided
	}
	provided := w.excludeCandidateWasExplicitlyProvided(parent)
	if w.explicitFolders == nil {
		w.explicitFolders = map[string]bool{}
	}
	w.explicitFolders[parent] = provided
	return provided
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
// the folders among paths, without duplicates, sorted.  Symbolic links are
// followed, as upstream's fs.promises.stat follows them.
func ExpandToListAllFiles(paths []string) ([]string, error) {
	return expandFiles(paths, nil)
}

// expandFiles lists files as ExpandToListAllFiles does, without entering
// the folders for which skipFolder, when not nil, returns true.
func expandFiles(paths []string, skipFolder func(path string) bool) ([]string, error) {
	var files []string
	var visitFolder func(path string) error
	visitFolder = func(path string) error {
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			child := filepath.Join(path, entry.Name())
			isDir := entry.IsDir()
			if entry.Type()&os.ModeSymlink != 0 {
				info, err := os.Stat(child)
				if err != nil {
					return err
				}
				isDir = info.IsDir()
			}
			if isDir {
				if skipFolder != nil && skipFolder(child) {
					continue
				}
				if err := visitFolder(child); err != nil {
					return err
				}
			} else {
				files = append(files, child)
			}
		}
		return nil
	}
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			files = append(files, p)
		} else if err := visitFolder(p); err != nil {
			return nil, err
		}
	}
	SortStrings(files)
	return slices.Compact(files), nil
}

// SortStrings sorts as JavaScript's Array.prototype.sort does without a
// compare function: by UTF-16 code units.  Strings that are not valid
// UTF-8 can compare equal by code units; they are ordered by their bytes.
func SortStrings(values []string) {
	if allSortByBytes(values) {
		slices.Sort(values)
		return
	}
	slices.SortFunc(values, func(a, b string) int {
		if c := CompareUTF16(a, b); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
}

// CompareUTF16 compares two strings by their UTF-16 code units, the order
// JavaScript compares strings in.  Bytes that are not valid UTF-8 count as
// U+FFFD.
func CompareUTF16(a, b string) int {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := a[ia], b[ib]
		if ca < utf8.RuneSelf && cb < utf8.RuneSelf {
			if ca != cb {
				return cmpInt(int(ca), int(cb))
			}
			ia++
			ib++
			continue
		}
		ra, sa := utf8.DecodeRuneInString(a[ia:])
		rb, sb := utf8.DecodeRuneInString(b[ib:])
		ia += sa
		ib += sb
		if ra == rb {
			continue
		}
		if ua, ub := utf16Key(ra), utf16Key(rb); ua != ub {
			return cmpInt(int(ua), int(ub))
		}
		// Two code points with the same high surrogate: their low
		// surrogates are in code point order.
		return cmpInt(int(ra), int(rb))
	}
	switch {
	case ia < len(a):
		return 1
	case ib < len(b):
		return -1
	}
	return 0
}

// allSortByBytes reports whether every value is valid UTF-8 without a code
// point from U+E000 up.  The byte order of such strings is their code point
// order and their UTF-16 order, so they sort faster by bytes.  Code points
// from U+E000 to U+FFFF are one UTF-16 code unit and code points above
// U+FFFF are two units starting below U+E000, so their orders differ.
func allSortByBytes(values []string) bool {
	for _, v := range values {
		for i := 0; i < len(v); i++ {
			// The first byte of the UTF-8 encoding of U+E000 is 0xEE.
			if v[i] >= 0xEE {
				return false
			}
		}
		if !utf8.ValidString(v) {
			return false
		}
	}
	return true
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	return 1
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
