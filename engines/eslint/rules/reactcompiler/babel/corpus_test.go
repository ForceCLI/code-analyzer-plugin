package babel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// corpusSource is an entry of testdata/corpus/sources.json.
type corpusSource struct {
	Name     string `json:"name"`
	Filename string `json:"filename"`
	Source   string `json:"source"`
}

// corpusAST is an entry of testdata/corpus/ast.json, written by
// generate/record-babel-ast.js.
type corpusAST struct {
	Name   string  `json:"name"`
	Parser string  `json:"parser"`
	Error  *string `json:"error"`
	SHA256 *string `json:"sha256"`
}

func loadJSONFile(t *testing.T, file string, v any) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
}

// corpusGroups returns the folders of testdata/corpus.
func corpusGroups(t *testing.T) []string {
	t.Helper()
	groups, err := filepath.Glob("testdata/corpus/*")
	if err != nil {
		t.Fatal(err)
	}
	return groups
}

// loadCorpusSources returns the sources of every group of the corpus.
func loadCorpusSources(t *testing.T) []corpusSource {
	t.Helper()
	var all []corpusSource
	for _, group := range corpusGroups(t) {
		var sources []corpusSource
		loadJSONFile(t, filepath.Join(group, "sources.json"), &sources)
		all = append(all, sources...)
	}
	return all
}

// loadCorpusASTs returns the recorded parse of every file of the corpus,
// by name.
func loadCorpusASTs(t *testing.T) map[string]corpusAST {
	t.Helper()
	m := map[string]corpusAST{}
	for _, group := range corpusGroups(t) {
		var list []corpusAST
		loadJSONFile(t, filepath.Join(group, "ast.json"), &list)
		for _, a := range list {
			m[a.Name] = a
		}
	}
	return m
}

// canonicalSHA256 returns the SHA-256 of the canonical JSON of a value, as
// generate/record-babel-ast.js computes it.
func canonicalSHA256(v any) (string, string) {
	text := JSON(v, true)
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:]), text
}

// oracleDiff describes where the canonical JSON of an AST differs from the
// JSON that record-babel-ast.js --full wrote to the folder named by the
// environment variable, or explains how to get that JSON.
func oracleDiff(env, name, got string) string {
	dir := os.Getenv(env)
	if dir == "" {
		return fmt.Sprintf("set %s to the --full folder of the recorder to see the difference", env)
	}
	data, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return err.Error()
	}
	want, err := ParseJSON(string(data))
	if err != nil {
		return err.Error()
	}
	gotValue, err := ParseJSON(got)
	if err != nil {
		return err.Error()
	}
	if d := firstDifference("", want, gotValue); d != "" {
		return d
	}
	return "the values are equal but their JSON differs"
}

func truncated(v any) string {
	s := JSON(v, true)
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

// firstDifference returns the path of the first difference between two
// values that ParseJSON returned, with both values, or "".
func firstDifference(path string, want, got any) string {
	differ := func() string {
		return fmt.Sprintf("%s:\n  want %s\n  got  %s", path, truncated(want), truncated(got))
	}
	switch w := want.(type) {
	case *Node:
		g, ok := got.(*Node)
		if !ok || g == nil || w == nil {
			if w == nil && g == nil && ok {
				return ""
			}
			return differ()
		}
		if w.Type != g.Type || w.Start != g.Start || w.End != g.End || w.HasOffsets != g.HasOffsets {
			return fmt.Sprintf("%s (type, start, end):\n  want %s %d %d\n  got  %s %d %d", path, w.Type, w.Start, w.End, g.Type, g.Start, g.End)
		}
		if JSON(w.Loc, true) != JSON(g.Loc, true) {
			return firstDifference(path+".loc", w.Loc, g.Loc)
		}
		return differentProps(path, w.Props, g.Props)
	case *Object:
		g, ok := got.(*Object)
		if !ok || g == nil || w == nil {
			return differ()
		}
		return differentProps(path, w.Props, g.Props)
	case []*Node:
		g, ok := got.([]*Node)
		if !ok {
			return differ()
		}
		for i := 0; i < len(w) && i < len(g); i++ {
			if d := firstDifference(fmt.Sprintf("%s[%d]", path, i), w[i], g[i]); d != "" {
				return d
			}
		}
		if len(w) != len(g) {
			return fmt.Sprintf("%s: want %d elements, got %d", path, len(w), len(g))
		}
		return ""
	}
	if JSON(want, true) != JSON(got, true) {
		return differ()
	}
	return ""
}

func differentProps(path string, want, got []Prop) string {
	gotMap := map[string]any{}
	for _, p := range got {
		gotMap[p.Key] = p.Value
	}
	wantMap := map[string]bool{}
	for _, p := range want {
		wantMap[p.Key] = true
		g, ok := gotMap[p.Key]
		if !ok {
			return fmt.Sprintf("%s.%s: missing, want %s", path, p.Key, truncated(p.Value))
		}
		if d := firstDifference(path+"."+p.Key, p.Value, g); d != "" {
			return d
		}
	}
	for _, p := range got {
		if !wantMap[p.Key] {
			return fmt.Sprintf("%s.%s: unexpected, got %s", path, p.Key, truncated(p.Value))
		}
	}
	return ""
}
