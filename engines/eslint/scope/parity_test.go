package scope

import (
	"bufio"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// upstreamEntry is a line of the output of internal/upstream/dump-scope.js.
type upstreamEntry struct {
	File  string          `json:"file"`
	Mode  string          `json:"mode"`
	Ext   string          `json:"ext"`
	Error string          `json:"error"`
	Dump  json.RawMessage `json:"dump"`
}

type upstreamDumpInput struct {
	SourceType    string `json:"sourceType"`
	InlineGlobals []struct {
		Name     string   `json:"name"`
		Value    string   `json:"value"`
		Comments [][2]int `json:"comments"`
	} `json:"inlineGlobals"`
	Exported []string `json:"exported"`
}

type nodeID [3]any

func idOf(n ast.Node) any {
	if n == nil {
		return nil
	}
	r := n.GetRange()
	return nodeID{n.Type(), r[0], r[1]}
}

type hashCount struct {
	Count int    `json:"count"`
	SHA1  string `json:"sha1"`
}

type dumpDef struct {
	Type   string `json:"type"`
	Name   any    `json:"name"`
	Node   any    `json:"node"`
	Parent any    `json:"parent,omitempty"`
	Index  *int   `json:"index,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Rest   bool   `json:"rest,omitempty"`
}

type dumpVariable struct {
	Name                         string    `json:"name"`
	Identifiers                  []any     `json:"identifiers,omitempty"`
	Defs                         []dumpDef `json:"defs,omitempty"`
	References                   []int     `json:"references,omitempty"`
	Tainted                      bool      `json:"tainted,omitempty"`
	Stack                        *bool     `json:"stack,omitempty"`
	EslintUsed                   bool      `json:"eslintUsed,omitempty"`
	EslintImplicitGlobalSetting  string    `json:"eslintImplicitGlobalSetting,omitempty"`
	EslintExplicitGlobal         bool      `json:"eslintExplicitGlobal,omitempty"`
	EslintExplicitGlobalComments [][2]int  `json:"eslintExplicitGlobalComments,omitempty"`
	Writeable                    *bool     `json:"writeable,omitempty"`
}

type dumpImplicit struct {
	Variables []dumpVariable `json:"variables"`
	Left      []int          `json:"left"`
}

type dumpScope struct {
	Type                    string         `json:"type"`
	Block                   any            `json:"block"`
	IsStrict                bool           `json:"isStrict"`
	Upper                   *int           `json:"upper"`
	VariableScope           int            `json:"variableScope"`
	ChildScopes             []int          `json:"childScopes"`
	Variables               []dumpVariable `json:"variables"`
	References              []int          `json:"references"`
	Through                 []int          `json:"through"`
	PlainGlobals            *hashCount     `json:"plainGlobals,omitempty"`
	FunctionExpressionScope bool           `json:"functionExpressionScope,omitempty"`
	Dynamic                 bool           `json:"dynamic,omitempty"`
	DirectCallToEvalScope   bool           `json:"directCallToEvalScope,omitempty"`
	ThisFound               bool           `json:"thisFound,omitempty"`
	Taints                  []string       `json:"taints,omitempty"`
	Set                     []string       `json:"set,omitempty"`
	Implicit                *dumpImplicit  `json:"implicit,omitempty"`
}

type dumpReference struct {
	Identifier       any    `json:"identifier"`
	Name             string `json:"name"`
	From             int    `json:"from"`
	Flag             int    `json:"flag"`
	Resolved         any    `json:"resolved,omitempty"`
	WriteExpr        any    `json:"writeExpr,omitempty"`
	Partial          bool   `json:"partial,omitempty"`
	Init             bool   `json:"init,omitempty"`
	Tainted          bool   `json:"tainted,omitempty"`
	IsTypeReference  bool   `json:"isTypeReference,omitempty"`
	IsValueReference *bool  `json:"isValueReference,omitempty"`
}

type dumpResult struct {
	SourceType    string          `json:"sourceType"`
	Scopes        []dumpScope     `json:"scopes"`
	References    []dumpReference `json:"references"`
	NodeScopes    [][2]any        `json:"nodeScopes"`
	Declared      [][2]any        `json:"declared"`
	GetScope      [][2]any        `json:"getScope"`
	InlineGlobals []any           `json:"inlineGlobals"`
	ConfigGlobals hashCount       `json:"configGlobals"`
	Exported      []string        `json:"exported"`
}

func hashGlobals(globals []Global) hashCount {
	h := sha1.New()
	for _, g := range globals {
		fmt.Fprintf(h, "%s=%s\n", g.Name, g.Value)
	}
	return hashCount{Count: len(globals), SHA1: hex.EncodeToString(h.Sum(nil))}
}

func isPlainGlobal(v *Variable) bool {
	return v.Scope.Type == TypeGlobal && len(v.Identifiers) == 0 && len(v.Defs) == 0 && len(v.References) == 0 &&
		!v.EslintExplicitGlobal && !v.EslintUsed && v.EslintImplicitGlobalSetting != ""
}

// dumpAnalysis writes the analysis in the format of dump-scope.js.
func dumpAnalysis(sm *ScopeManager, program *ast.Program, keys map[string][]string, configGlobals []Global) dumpResult {
	scopeIndex := map[*Scope]int{}
	for i, s := range sm.Scopes {
		scopeIndex[s] = i
	}
	var refs []*Reference
	refIndex := map[*Reference]int{}
	refID := func(r *Reference) int {
		if i, ok := refIndex[r]; ok {
			return i
		}
		refIndex[r] = len(refs)
		refs = append(refs, r)
		return refIndex[r]
	}
	for _, s := range sm.Scopes {
		for _, r := range s.References {
			refID(r)
		}
	}
	varID := func(v *Variable) any {
		if i, ok := scopeIndex[v.Scope]; ok && v.Scope.Set[v.Name] == v {
			return []any{i, v.Name}
		}
		return []any{-1, v.Name}
	}
	defOut := func(d *Definition) dumpDef {
		o := dumpDef{Type: d.Type, Name: idOf(d.Name), Node: idOf(d.Node), Kind: d.Kind, Rest: d.Rest}
		if d.Parent != nil {
			o.Parent = idOf(d.Parent)
		}
		if d.Index >= 0 {
			i := d.Index
			o.Index = &i
		}
		return o
	}
	varOut := func(v *Variable) dumpVariable {
		o := dumpVariable{Name: v.Name, Tainted: v.Tainted, EslintUsed: v.EslintUsed,
			EslintImplicitGlobalSetting: v.EslintImplicitGlobalSetting, EslintExplicitGlobal: v.EslintExplicitGlobal,
			Writeable: v.Writeable}
		for _, id := range v.Identifiers {
			o.Identifiers = append(o.Identifiers, idOf(id))
		}
		for _, d := range v.Defs {
			o.Defs = append(o.Defs, defOut(d))
		}
		for _, r := range v.References {
			o.References = append(o.References, refID(r))
		}
		if !v.Stack {
			f := false
			o.Stack = &f
		}
		if v.EslintExplicitGlobalComments != nil {
			o.EslintExplicitGlobalComments = [][2]int{}
			for _, c := range v.EslintExplicitGlobalComments {
				o.EslintExplicitGlobalComments = append(o.EslintExplicitGlobalComments, [2]int(c.Range))
			}
		}
		return o
	}
	out := dumpResult{References: []dumpReference{}, NodeScopes: [][2]any{}, Declared: [][2]any{}, GetScope: [][2]any{}}
	out.SourceType = program.SourceType
	for _, s := range sm.Scopes {
		o := dumpScope{
			Type:                    s.Type,
			Block:                   idOf(s.Block),
			IsStrict:                s.IsStrict,
			VariableScope:           scopeIndex[s.VariableScope],
			ChildScopes:             []int{},
			Variables:               []dumpVariable{},
			References:              []int{},
			Through:                 []int{},
			FunctionExpressionScope: s.FunctionExpressionScope,
			// typescript-eslint keeps dynamic private.
			Dynamic:               s.Dynamic && !sm.ts,
			DirectCallToEvalScope: s.DirectCallToEvalScope,
			ThisFound:             s.ThisFound,
		}
		if s.Upper != nil {
			u := scopeIndex[s.Upper]
			o.Upper = &u
		}
		for _, c := range s.ChildScopes {
			o.ChildScopes = append(o.ChildScopes, scopeIndex[c])
		}
		h := sha1.New()
		plain := 0
		for _, v := range s.Variables {
			if isPlainGlobal(v) {
				plain++
				fmt.Fprintf(h, "%s=%s=%v\n", v.Name, v.EslintImplicitGlobalSetting, v.Writeable != nil && *v.Writeable)
				continue
			}
			o.Variables = append(o.Variables, varOut(v))
		}
		if plain > 0 {
			o.PlainGlobals = &hashCount{Count: plain, SHA1: hex.EncodeToString(h.Sum(nil))}
		}
		for _, r := range s.References {
			o.References = append(o.References, refID(r))
		}
		for _, r := range s.Through {
			o.Through = append(o.Through, refID(r))
		}
		for name, tainted := range s.Taints {
			if tainted {
				o.Taints = append(o.Taints, name)
			}
		}
		sort.Strings(o.Taints)
		if len(s.Set) != len(s.Variables) {
			o.Set = []string{}
			for name := range s.Set {
				o.Set = append(o.Set, name)
			}
		}
		if s.Implicit != nil {
			o.Implicit = &dumpImplicit{Variables: []dumpVariable{}, Left: []int{}}
			for _, v := range s.Implicit.Variables {
				o.Implicit.Variables = append(o.Implicit.Variables, varOut(v))
			}
			for _, r := range s.Implicit.Left {
				o.Implicit.Left = append(o.Implicit.Left, refID(r))
			}
		}
		out.Scopes = append(out.Scopes, o)
	}
	for i := 0; i < len(refs); i++ {
		r := refs[i]
		o := dumpReference{Identifier: idOf(r.Identifier), Name: r.Name(), From: scopeIndex[r.From], Flag: r.Flag,
			Tainted: r.Tainted, IsTypeReference: r.IsTypeReference}
		if r.Resolved != nil {
			o.Resolved = varID(r.Resolved)
		}
		if r.IsWrite() {
			if r.WriteExpr == nil {
				o.WriteExpr = json.RawMessage("null")
			} else {
				o.WriteExpr = idOf(r.WriteExpr)
			}
			o.Partial = r.Partial
			o.Init = r.Init
		}
		if !r.IsValueReference {
			f := false
			o.IsValueReference = &f
		}
		out.References = append(out.References, o)
	}
	kv := keyVisitor{keys: keys}
	var walk func(n ast.Node, parentScope *Scope)
	walk = func(n ast.Node, parentScope *Scope) {
		if all := sm.AcquireAll(n); len(all) > 0 {
			var is []int
			for _, s := range all {
				is = append(is, scopeIndex[s])
			}
			out.NodeScopes = append(out.NodeScopes, [2]any{idOf(n), is})
		}
		if vars := sm.GetDeclaredVariables(n); len(vars) > 0 {
			var ids []any
			for _, v := range vars {
				ids = append(ids, varID(v))
			}
			out.Declared = append(out.Declared, [2]any{idOf(n), ids})
		}
		s := sm.GetScope(n)
		if s != parentScope {
			out.GetScope = append(out.GetScope, [2]any{idOf(n), scopeIndex[s]})
		}
		kv.eachChild(n, func(c ast.Node) { walk(c, s) })
	}
	walk(program, nil)
	out.ConfigGlobals = hashGlobals(configGlobals)
	return out
}

// diffJSON appends to out the paths where a and b differ.
func diffJSON(path string, a, b any, out *[]string, limit int) {
	if len(*out) >= limit {
		return
	}
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok {
			*out = append(*out, fmt.Sprintf("%s: got %s, want %s", path, short(a), short(b)))
			return
		}
		keys := map[string]bool{}
		for k := range av {
			keys[k] = true
		}
		for k := range bv {
			keys[k] = true
		}
		var sorted []string
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			diffJSON(path+"."+k, av[k], bv[k], out, limit)
		}
	case []any:
		bv, ok := b.([]any)
		if !ok {
			*out = append(*out, fmt.Sprintf("%s: got %s, want %s", path, short(a), short(b)))
			return
		}
		n := len(av)
		if len(bv) > n {
			n = len(bv)
		}
		for i := 0; i < n; i++ {
			var x, y any
			if i < len(av) {
				x = av[i]
			}
			if i < len(bv) {
				y = bv[i]
			}
			diffJSON(fmt.Sprintf("%s[%d]", path, i), x, y, out, limit)
		}
	default:
		if !reflect.DeepEqual(a, b) {
			*out = append(*out, fmt.Sprintf("%s: got %s, want %s", path, short(a), short(b)))
		}
	}
}

func short(v any) string {
	b, _ := json.Marshal(v)
	s := string(b)
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}

// parityMode holds how the Go side analyzes a file of a dump mode.
type parityMode struct {
	ts      bool
	parse   estree.Options
	options Options
	globals []Global
	keys    map[string][]string
}

func modeFor(mode, ext string, dumpSourceType string) parityMode {
	switch mode {
	case "ts":
		return parityMode{
			parse:   estree.Options{TypeScript: true, JSX: ext == ".tsx", SourceType: "module"},
			globals: ConfigGlobals(2026, "module", EngineBaseConfigGlobals),
			keys:    tsChildVisitorKeys,
			ts:      true,
		}
	case "espree":
		sourceType := "module"
		if ext == ".cjs" {
			sourceType = "commonjs"
		}
		return parityMode{
			parse:   estree.Options{JSX: true, SourceType: sourceType},
			options: ESLintOptions(2026, sourceType, false, false),
			globals: ConfigGlobals(2026, sourceType, EngineBaseConfigGlobals),
			keys:    espreeChildVisitorKeys,
		}
	default:
		languageSourceType := "module"
		if ext == ".cjs" {
			languageSourceType = "commonjs"
		}
		if dumpSourceType == "" {
			dumpSourceType = "module"
		}
		// The LWC configurations apply to every JavaScript extension but
		// .jsx; the base JavaScript configuration, which reuses the
		// language options of the first LWC configuration, applies to all.
		languageGlobals := MergeGlobals(EngineBaseConfigGlobals, LWCConfigGlobals)
		if ext != ".jsx" {
			languageGlobals = MergeGlobals(languageGlobals, JestConfigGlobals, LightningConfigGlobals)
		}
		return parityMode{
			parse:   estree.Options{JSX: true, Flavor: estree.FlavorBabel, SourceType: dumpSourceType},
			options: BabelOptions(dumpSourceType, false),
			globals: ConfigGlobals(2026, languageSourceType, languageGlobals),
			keys:    babelChildVisitorKeys,
		}
	}
}

// compareEntry analyzes the file of a dump entry and returns the
// differences from the dump, or an error when the file does not parse.
func compareEntry(e upstreamEntry, source string, limit int) ([]string, error) {
	var in upstreamDumpInput
	if err := json.Unmarshal(e.Dump, &in); err != nil {
		return nil, err
	}
	ext := e.Ext
	if ext == "" {
		ext = filepath.Ext(e.File)
	}
	m := modeFor(e.Mode, ext, in.SourceType)
	program, err := estree.Parse(source, m.parse)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	var sm *ScopeManager
	if m.ts {
		sm, err = AnalyzeTS(program, TSOptions{SourceType: "module"})
	} else {
		sm, err = Analyze(program, m.options)
	}
	if err != nil {
		return nil, fmt.Errorf("analyze: %w", err)
	}
	var inline []InlineGlobal
	for _, g := range in.InlineGlobals {
		ig := InlineGlobal{Name: g.Name, Value: g.Value}
		for _, r := range g.Comments {
			for i := range program.Comments {
				if program.Comments[i].Range == ast.Range(r) {
					ig.Comments = append(ig.Comments, &program.Comments[i])
				}
			}
		}
		inline = append(inline, ig)
	}
	AddDeclaredGlobals(sm.GlobalScope, m.globals, inline)
	MarkExportedVariables(sm.GlobalScope, in.Exported)

	got := dumpAnalysis(sm, program, m.keys, m.globals)
	gotJSON, _ := json.Marshal(got)
	var gotAny, wantAny map[string]any
	_ = json.Unmarshal(gotJSON, &gotAny)
	if err := json.Unmarshal(e.Dump, &wantAny); err != nil {
		return nil, err
	}
	// The inputs are not results.
	for _, k := range []string{"inlineGlobals", "exported"} {
		delete(gotAny, k)
		delete(wantAny, k)
	}
	// The end of the Program range differs between parsers (Babel ends it
	// at the end of the text, espree at the last token); it is not a
	// result of the analysis.
	normalizeProgramRange(gotAny)
	normalizeProgramRange(wantAny)
	var diffs []string
	diffJSON("", gotAny, wantAny, &diffs, limit)
	return diffs, nil
}

// normalizeProgramRange sets the end of every ["Program", start, end] node
// id in v to 0.
func normalizeProgramRange(v any) {
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case map[string]any:
			for _, c := range t {
				walk(c)
			}
		case []any:
			if len(t) == 3 && t[0] == "Program" {
				t[2] = 0.0
				return
			}
			for _, c := range t {
				walk(c)
			}
		}
	}
	walk(v)
}

func readDump(t *testing.T, path string) []upstreamEntry {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var entries []upstreamEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<20), 64<<20)
	for sc.Scan() {
		var e upstreamEntry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return entries
}

// TestUpstreamParity_samples compares the analysis of the files in
// testdata/samples with the dumps of ESLint 9.39.5 in testdata, written by
//
//	cd testdata && node ../internal/upstream/dump-scope.js --mode default samples/* > upstream_default.jsonl
//	cd testdata && node ../internal/upstream/dump-scope.js --mode espree samples/* > upstream_espree.jsonl
//	cd testdata && node ../internal/upstream/dump-scope.js --mode ts samples_ts/* > upstream_ts.jsonl
func TestUpstreamParity_samples(t *testing.T) {
	for _, dump := range []string{"upstream_default.jsonl", "upstream_espree.jsonl", "upstream_ts.jsonl"} {
		for _, e := range readDump(t, filepath.Join("testdata", dump)) {
			t.Run(e.Mode+"/"+filepath.Base(e.File), func(t *testing.T) {
				if e.Error != "" {
					t.Skipf("upstream error: %s", e.Error)
				}
				src, err := os.ReadFile(filepath.Join("testdata", e.File))
				if err != nil {
					t.Fatal(err)
				}
				diffs, err := compareEntry(e, string(src), 20)
				if err != nil {
					t.Fatal(err)
				}
				for _, d := range diffs {
					t.Error(d)
				}
			})
		}
	}
}

// TestUpstreamParity_corpus compares the analysis of the files of a dump
// that SCOPE_PARITY_DUMP names (paths in the dump are absolute or relative
// to the dump's folder) and reports how many match.
func TestUpstreamParity_corpus(t *testing.T) {
	dumpPath := os.Getenv("SCOPE_PARITY_DUMP")
	if dumpPath == "" {
		t.Skip("SCOPE_PARITY_DUMP is not set")
	}
	entries := readDump(t, dumpPath)
	var match, differ, upstreamErr, goErr int
	var report []string
	for _, e := range entries {
		if e.Error != "" {
			upstreamErr++
			continue
		}
		path := e.File
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(dumpPath), path)
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		diffs, err := compareEntry(e, string(src), 5)
		if err != nil {
			goErr++
			report = append(report, fmt.Sprintf("%s: %v", e.File, err))
			continue
		}
		if len(diffs) == 0 {
			match++
			continue
		}
		differ++
		report = append(report, fmt.Sprintf("%s:\n\t%s", e.File, strings.Join(diffs, "\n\t")))
	}
	t.Logf("match %d, differ %d, Go parse or analysis error %d, upstream error %d", match, differ, goErr, upstreamErr)
	if out := os.Getenv("SCOPE_PARITY_REPORT"); out != "" {
		_ = os.WriteFile(out, []byte(strings.Join(report, "\n")+"\n"), 0o644)
	} else {
		for _, r := range report {
			t.Log(r)
		}
	}
}
