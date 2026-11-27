package importplugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	interopMu    sync.Mutex
	interopCache = map[string]bool{}
)

// isESModuleInterop ports isEsModuleInterop of src/exportMap/typescript.js:
// the compilerOptions.esModuleInterop of the tsconfig.json that
// tsconfig-paths finds from the working directory (or TS_NODE_PROJECT),
// following "extends". With it, a module with named exports and no
// default export also has a default export.
func isESModuleInterop(cwd string) bool {
	interopMu.Lock()
	defer interopMu.Unlock()
	if v, ok := interopCache[cwd]; ok {
		return v
	}
	v := false
	if path := findTSConfig(cwd); path != "" {
		if options := readCompilerOptions(path, 0); options != nil {
			v, _ = options["esModuleInterop"].(bool)
		}
	}
	interopCache[cwd] = v
	return v
}

func findTSConfig(cwd string) string {
	if project := os.Getenv("TS_NODE_PROJECT"); project != "" {
		if info, err := os.Lstat(project); err == nil && info.IsDir() {
			return filepath.Join(project, "tsconfig.json")
		}
		if filepath.IsAbs(project) {
			return project
		}
		return filepath.Join(cwd, project)
	}
	if info, err := os.Stat(cwd); err == nil && !info.IsDir() {
		return cwd
	}
	dir := cwd
	for {
		candidate := filepath.Join(dir, "tsconfig.json")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// readCompilerOptions reads the compilerOptions of a tsconfig file merged
// over those of the files it extends.
func readCompilerOptions(path string, depth int) map[string]any {
	if depth > 20 {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var config map[string]any
	if json.Unmarshal([]byte(stripJSONC(string(data))), &config) != nil {
		return nil
	}
	options := map[string]any{}
	var bases []string
	switch e := config["extends"].(type) {
	case string:
		bases = []string{e}
	case []any:
		for _, item := range e {
			if s, ok := item.(string); ok {
				bases = append(bases, s)
			}
		}
	}
	for _, base := range bases {
		if basePath := resolveExtends(base, filepath.Dir(path)); basePath != "" {
			for k, v := range readCompilerOptions(basePath, depth+1) {
				options[k] = v
			}
		}
	}
	if own, ok := config["compilerOptions"].(map[string]any); ok {
		for k, v := range own {
			options[k] = v
		}
	}
	return options
}

func resolveExtends(base, dir string) string {
	if strings.HasPrefix(base, ".") || filepath.IsAbs(base) {
		p := base
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, base)
		}
		if isFile(p) {
			return p
		}
		if isFile(p + ".json") {
			return p + ".json"
		}
		return ""
	}
	for d := dir; ; d = filepath.Dir(d) {
		candidate := filepath.Join(d, "node_modules", base)
		if isFile(candidate) {
			return candidate
		}
		if isFile(candidate + ".json") {
			return candidate + ".json"
		}
		if isFile(filepath.Join(candidate, "tsconfig.json")) {
			return filepath.Join(candidate, "tsconfig.json")
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

// stripJSONC removes comments and trailing commas from JSON with
// comments, as TypeScript reads tsconfig files.
func stripJSONC(s string) string {
	var b strings.Builder
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			b.WriteByte(c)
			if c == '\\' && i+1 < len(s) {
				i++
				b.WriteByte(s[i])
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch {
		case c == '"':
			inString = true
			b.WriteByte(c)
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			for i < len(s) && s[i] != '\n' {
				i++
			}
			b.WriteByte('\n')
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			i += 2
			for i+1 < len(s) && !(s[i] == '*' && s[i+1] == '/') {
				i++
			}
			i++
		case c == ',':
			j := i + 1
			for j < len(s) && strings.ContainsRune(" \t\r\n", rune(s[j])) {
				j++
			}
			if j < len(s) && (s[j] == '}' || s[j] == ']') {
				continue
			}
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
