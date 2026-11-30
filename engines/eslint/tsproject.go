package eslint

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// projectServiceError returns the parsing error that typescript-eslint's
// project service gives a TypeScript file that is not part of a TypeScript
// project, or "". Upstream's TypeScript base configuration sets
// projectService, so such files are not analyzed.
//
// The project of a file is the tsconfig.json nearest to it. The file is
// part of it when the configuration's "files" or "include" patterns match
// it and its "exclude" patterns do not, as TypeScript decides. This port
// does not follow "extends" and does not look for other projects when the
// nearest one does not include the file.
func projectServiceError(file string) string {
	notFound := projectServiceNotFound(file)
	for dir := filepath.Dir(file); ; {
		config := filepath.Join(dir, "tsconfig.json")
		if data, err := os.ReadFile(config); err == nil {
			if tsconfigIncludes(dir, data, file) {
				return ""
			}
			return notFound
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return notFound
		}
		dir = parent
	}
}

// projectServiceNotFound is typescript-eslint's parsing error for a file
// that no project includes.
func projectServiceNotFound(file string) string {
	return file + " was not found by the project service. Consider either including it in the tsconfig.json or including it in allowDefaultProject."
}

type tsconfigFile struct {
	Files   []string `json:"files"`
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

func tsconfigIncludes(dir string, data []byte, file string) bool {
	var config tsconfigFile
	if err := json.Unmarshal(stripJSONC(data), &config); err != nil {
		// TypeScript reports an invalid configuration file; treat the file
		// as part of it.
		return true
	}
	relative, err := filepath.Rel(dir, file)
	if err != nil || strings.HasPrefix(relative, "..") {
		return false
	}
	relative = filepath.ToSlash(relative)
	for _, f := range config.Files {
		if filepath.ToSlash(filepath.Clean(f)) == relative {
			return true
		}
	}
	include := config.Include
	if include == nil && config.Files == nil {
		include = []string{"**/*"}
	}
	exclude := config.Exclude
	if exclude == nil {
		exclude = []string{"node_modules", "bower_components", "jspm_packages"}
	}
	return matchesTSPatterns(dir, include, relative) && !matchesTSPatterns(dir, exclude, relative)
}

// matchesTSPatterns matches a path relative to the configuration folder
// against include or exclude patterns: a pattern names a file, or a folder
// whose files it includes, and may use * , ? and **/.
func matchesTSPatterns(dir string, patterns []string, relative string) bool {
	for _, pattern := range patterns {
		p := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(pattern)), "./")
		if p == "." {
			p = ""
		}
		candidates := []string{p}
		last := p[strings.LastIndex(p, "/")+1:]
		if !strings.ContainsAny(last, "*?") && !strings.Contains(last, ".") {
			// A folder without wildcards includes its files.
			candidates = append(candidates, strings.TrimPrefix(p+"/**/*", "/"))
		}
		for _, c := range candidates {
			if c == "" {
				continue
			}
			if ok, _ := doublestar.Match(c, relative); ok {
				return true
			}
		}
	}
	return false
}

// stripJSONC removes the comments and trailing commas that tsconfig.json
// files may have.
func stripJSONC(data []byte) []byte {
	var out []byte
	inString := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			out = append(out, c)
			if c == '\\' && i+1 < len(data) {
				i++
				out = append(out, data[i])
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch {
		case c == '"':
			inString = true
			out = append(out, c)
		case c == '/' && i+1 < len(data) && data[i+1] == '/':
			for i < len(data) && data[i] != '\n' {
				i++
			}
			out = append(out, '\n')
		case c == '/' && i+1 < len(data) && data[i+1] == '*':
			i += 2
			for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
				i++
			}
			i++
		case c == ',':
			j := i + 1
			for j < len(data) && (data[j] == ' ' || data[j] == '\t' || data[j] == '\n' || data[j] == '\r') {
				j++
			}
			if j < len(data) && (data[j] == '}' || data[j] == ']') {
				continue
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}
