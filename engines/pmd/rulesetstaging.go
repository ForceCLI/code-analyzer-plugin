package pmd

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// This file ports ruleset-staging.ts of code-analyzer-pmd-engine 0.48.0.
// The engine runs Java in its own installation folder, so PMD does not
// find a ruleset that a custom ruleset references by a path relative to
// the folder Code Analyzer runs from. The engine copies such rulesets
// into a folder that it puts last on the Java class path, where PMD finds
// them as class path resources. The port does not copy the files: the
// resources look the staged names up in a map to the files.

// ruleRefPattern is RULE_REF_REGEX: the ref attribute of a rule element,
// found anywhere in the text of a file, comments included.
var ruleRefPattern = regexp.MustCompile(`(?i)<rule\b[^>]*?\bref\s*=\s*["']([^"']+)["']`)

// relativeXMLRefPattern is the pattern of extractRelativeXmlPath: the part
// of a reference up to the first ".xml" that ends it or is followed by "/".
var relativeXMLRefPattern = regexp.MustCompile(`(?is)^(.*?\.xml)(/.*)?$`)

// stageReferencedRulesets is stageReferencedRulesets: the rulesets that
// rulesetFiles reference, directly or through other staged rulesets, by
// a relative path that names a regular file of baseFolder (after
// resolving symbolic links, the file must be inside baseFolder). A
// relative entry of rulesetFiles is staged itself. The result maps the
// normalized relative path, the name of the staged copy on the class path,
// to the file; it is nil when nothing is staged.
func stageReferencedRulesets(rulesetFiles []string, baseFolder string) map[string]string {
	realBase, err := filepath.EvalSymlinks(baseFolder)
	if err != nil {
		realBase = baseFolder
	}
	realBase, _ = filepath.Abs(realBase)
	var staged map[string]string
	visited := map[string]bool{}
	var queue []string
	stageRef := func(ref string) {
		rel, ok := extractRelativeXMLPath(ref)
		if !ok {
			return
		}
		source, ok := resolveStageableFile(rel, realBase)
		if !ok {
			return
		}
		if staged == nil {
			staged = map[string]string{}
		}
		staged[rel] = source
		queue = append(queue, source)
	}
	for _, f := range rulesetFiles {
		if filepath.IsAbs(f) {
			queue = append(queue, f)
		} else {
			stageRef(f)
		}
	}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if visited[current] {
			continue
		}
		visited[current] = true
		data, err := os.ReadFile(current)
		if err != nil {
			// Not a readable file, such as a ruleset in a jar file.
			continue
		}
		for _, m := range ruleRefPattern.FindAllStringSubmatch(string(data), -1) {
			stageRef(m[1])
		}
	}
	return staged
}

// extractRelativeXMLPath is extractRelativeXmlPath: the normalized path of
// the ruleset file of a reference, if the reference names an .xml file by
// a relative path.
func extractRelativeXMLPath(ref string) (string, bool) {
	m := relativeXMLRefPattern.FindStringSubmatch(ref)
	if m == nil {
		return "", false
	}
	candidate := m[1]
	if strings.HasPrefix(candidate, "/") || isWin32Absolute(candidate) {
		return "", false
	}
	return nodeNormalize(candidate), true
}

// isWin32Absolute is path.win32.isAbsolute: a path that starts with a
// separator, or a drive letter, a colon and a separator.
func isWin32Absolute(p string) bool {
	if p == "" {
		return false
	}
	if p[0] == '/' || p[0] == '\\' {
		return true
	}
	return len(p) >= 3 && isASCIILetter(p[0]) && p[1] == ':' && (p[2] == '/' || p[2] == '\\')
}

func isASCIILetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// nodeNormalize is Node's path.normalize on POSIX: "." segments and
// repeated separators are removed and ".." segments resolved, leading
// ".." segments of a relative path kept, and a trailing separator kept.
func nodeNormalize(p string) string {
	if p == "" {
		return "."
	}
	out := path.Clean(p)
	if strings.HasSuffix(p, "/") && out != "/" {
		out += "/"
	}
	return out
}

// resolveStageableFile is resolveStageableFile: the file a relative path
// names in the base folder, with symbolic links resolved, if it is a
// regular file inside the base folder.
func resolveStageableFile(rel, realBase string) (string, bool) {
	real, err := filepath.EvalSymlinks(filepath.Join(realBase, rel))
	if err != nil {
		return "", false
	}
	real, err = filepath.Abs(real)
	if err != nil {
		return "", false
	}
	relToBase, err := filepath.Rel(realBase, real)
	if err != nil || relToBase == "." || strings.HasPrefix(relToBase, "..") || filepath.IsAbs(relToBase) {
		return "", false
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return real, true
}

// stagedResourceName is the name under which a class path resource name
// finds a staged file: the class loader of a folder resolves "." and ".."
// segments and finds no file outside the folder.
func stagedResourceName(name string) (string, bool) {
	clean := path.Clean(strings.TrimPrefix(name, "/"))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	return clean, true
}
