package babel

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// scopeRecord is an entry of testdata/scope/<group>.json, written by
// generate/record-babel-scope.js.
type scopeRecord struct {
	Name       string  `json:"name"`
	SHA256     *string `json:"sha256"`
	ParseError bool    `json:"parseError"`
}

// scopeCorpus returns the sources of the scope tests: the corpus groups and
// the files of testdata/scope/cases.
func scopeCorpus(t *testing.T) map[string][]corpusSource {
	t.Helper()
	groups := map[string][]corpusSource{}
	for _, group := range corpusGroups(t) {
		var sources []corpusSource
		loadJSONFile(t, filepath.Join(group, "sources.json"), &sources)
		groups[filepath.Base(group)] = sources
	}
	entries, err := os.ReadDir("testdata/scope/cases")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join("testdata/scope/cases", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		name := "scope-cases/" + e.Name()
		groups["scope-cases"] = append(groups["scope-cases"], corpusSource{Name: name, Filename: name, Source: string(data)})
	}
	return groups
}

// scopeTestAST returns the AST of a source: the AST that
// record-babel-ast.js or record-babel-scope.js recorded when
// BABEL_SCOPE_USE_RECORDED_AST is set (read from BABEL_AST_ORACLE), Parse's
// otherwise.
func scopeTestAST(s corpusSource) (*Node, error) {
	if os.Getenv("BABEL_SCOPE_USE_RECORDED_AST") != "" {
		data, err := os.ReadFile(filepath.Join(os.Getenv("BABEL_AST_ORACLE"), s.Name+".json"))
		if err != nil {
			return nil, err
		}
		v, err := ParseJSON(string(data))
		if err != nil {
			return nil, err
		}
		return v.(*Node), nil
	}
	return Parse(s.Source, s.Filename)
}

func nodeStart(n *Node) any {
	if n == nil || !n.HasOffsets {
		return nil
	}
	return n.Start
}

func pathStarts(paths []*NodePath) []any {
	out := []any{}
	for _, p := range paths {
		out = append(out, nodeStart(p.Node))
	}
	return out
}

func stringList(list []string) []any {
	out := []any{}
	for _, s := range list {
		out = append(out, s)
	}
	return out
}

// dumpTestScope is dumpScope of record-babel-scope.js.
func dumpTestScope(scope *Scope) *Object {
	bindings := []any{}
	for _, name := range scope.Bindings.Keys() {
		b, _ := scope.Bindings.Get(name)
		if b == nil {
			bindings = append(bindings, []any{name, nil})
			continue
		}
		bindings = append(bindings, []any{
			name, b.Kind, b.Identifier.Start, b.Identifier.End, b.References,
			pathStarts(b.ReferencePaths), b.Constant, pathStarts(b.ConstantViolations), b.Path.Type, b.Scope == scope,
		})
	}
	var uids, references []string
	for _, k := range scope.Uids.Keys() {
		if v, _ := scope.Uids.Get(k); v {
			uids = append(uids, k)
		}
	}
	for _, k := range scope.References.Keys() {
		if v, _ := scope.References.Get(k); v {
			references = append(references, k)
		}
	}
	return NewObject(
		"block", scope.Block.Type,
		"start", nodeStart(scope.Block),
		"end", scope.Block.End,
		"bindings", bindings,
		"labels", stringList(scope.Labels.Keys()),
		"globals", stringList(scope.Globals.Keys()),
		"uids", stringList(uids),
		"references", stringList(references),
	)
}

// collectTestScopes is collect of record-babel-scope.js.
func collectTestScopes(program *NodePath) ([]*Scope, []any) {
	scopes := []*Scope{program.Scope}
	idents := []any{}
	program.Traverse(NewVisitor().EnterAll(func(p *NodePath, _ any) {
		if p.Scope != nil && !slices.Contains(scopes, p.Scope) {
			scopes = append(scopes, p.Scope)
		}
		if p.Is("Identifier") || p.Is("JSXIdentifier") {
			idents = append(idents, []any{nodeStart(p.Node), p.Node.Type, p.IsReferencedIdentifier(), p.IsBindingIdentifier()})
		}
	}), nil)
	return scopes, idents
}

func dumpTestScopes(scopes []*Scope) []any {
	out := []any{}
	for _, s := range scopes {
		out = append(out, dumpTestScope(s))
	}
	return out
}

var scopeDirective = regexp.MustCompile(`@(rename|uid)\s+([^\n*]*)`)

func astSHA256(file *Node) string {
	sum := sha256.Sum256([]byte(JSON(file, true)))
	return hex.EncodeToString(sum[:])
}

// traceTest is trace of record-babel-scope.js.
func traceTest(program *NodePath) []any {
	out := []any{}
	s := func(p *NodePath) any {
		if p == nil {
			return nil
		}
		return nodeStart(p.Node)
	}
	v := NewVisitor()
	v.Enter("Function", func(p *NodePath, _ any) {
		var fnScope any
		if f := p.Scope.GetFunctionParent(); f != nil {
			fnScope = nodeStart(f.Block)
		}
		out = append(out, []any{"F>", s(p), p.Node.Type, s(p.GetFunctionParent()), fnScope})
	})
	v.Exit("Function", func(p *NodePath, _ any) {
		out = append(out, []any{"F<", s(p)})
	})
	v.Enter("ClassDeclaration", func(p *NodePath, _ any) {
		out = append(out, []any{"C", s(p)})
		p.Skip()
	})
	v.Enter("TSTypeAnnotation", func(p *NodePath, _ any) { p.Skip() })
	v.Enter("TypeAnnotation", func(p *NodePath, _ any) { p.Skip() })
	v.Enter("Expression", func(p *NodePath, _ any) {
		out = append(out, []any{"E", s(p), p.Node.Type, p.IsReferencedIdentifier()})
	})
	v.Enter("ReferencedIdentifier", func(p *NodePath, _ any) {
		name := p.Node.Name()
		b := p.Scope.GetBinding(name)
		var start, kind any
		if b != nil {
			start, kind = b.Identifier.Start, b.Kind
		}
		out = append(out, []any{"R", s(p), name, start, kind, p.Scope.HasBinding(name), p.Scope.HasGlobal(name), p.Scope.HasReference(name)})
	})
	v.Enter("JSXElement|JSXFragment", func(p *NodePath, _ any) {
		out = append(out, []any{"J", s(p)})
	})
	v.Exit("JSX", func(p *NodePath, _ any) {
		out = append(out, []any{"X", s(p), p.Node.Type})
	})
	v.Enter("Scope", func(p *NodePath, _ any) {
		out = append(out, []any{"S", s(p), len(p.Scope.Bindings.Keys())})
	})
	v.Enter("CallExpression", func(p *NodePath, _ any) {
		callee := p.Get("callee")
		var first any
		if len(p.Node.Children("arguments")) > 0 {
			first = p.Get("arguments.0").Node.Type
		}
		var stmt any
		if err := CatchTraverseError(func() { stmt = s(p.GetStatementParent()) }); err != nil {
			stmt = err.Error()
		}
		var listKey any
		if p.ListKey != "" {
			listKey = p.ListKey
		}
		out = append(out, []any{"call", s(p), callee.IsExpression(), callee.Is("Identifier"), first,
			s(p.FindParent(func(x *NodePath) bool { return x.IsStatement() })), stmt, p.ParentPath.Type, p.KeyValue(), listKey})
	})
	v.Enter("AssignmentExpression", func(p *NodePath, _ any) {
		out = append(out, []any{"A", s(p), p.Get("left").Is("LVal"), stringList(p.GetAssignmentIdentifiers().Names)})
	})
	v.Enter("VariableDeclarator", func(p *NodePath, _ any) {
		out = append(out, []any{"V", s(p), stringList(p.GetBindingIdentifiers().Names), stringList(p.GetOuterBindingIdentifiers().Names)})
	})
	program.Traverse(v, nil)
	return out
}

// dumpTestFile is dump of record-babel-scope.js.
func dumpTestFile(file *File, source string) *Object {
	program := file.Path
	scopes, idents := collectTestScopes(program)
	result := NewObject("scopes", dumpTestScopes(scopes), "idents", idents, "trace", traceTest(program))
	ops := []any{}
	programScope := program.Scope
	fnScope := programScope
	for _, s := range scopes {
		if s.Path.Is("Function") {
			fnScope = s
			break
		}
	}
	ops = append(ops,
		[]any{"uid", programScope.GenerateUid("temp")},
		[]any{"uid", programScope.GenerateUid("temp")},
		[]any{"uid", fnScope.GenerateUid("t")},
		[]any{"uid", fnScope.GenerateUid("temp")},
		[]any{"uid", fnScope.GenerateUid("_foo12")},
		[]any{"uidIdentifier", fnScope.GenerateUidIdentifier("$").Name()},
		[]any{"uid", programScope.GenerateUid("Component")},
	)
	if fnScope != programScope {
		name := ""
		for _, k := range fnScope.Bindings.Keys() {
			if b, _ := fnScope.Bindings.Get(k); b != nil {
				name = k
				break
			}
		}
		if name != "" {
			fnScope.Rename(name, name+"_0")
			ops = append(ops, []any{"rename", name, astSHA256(file.AST), stringList(fnScope.Bindings.Keys()), fnScope.HasBinding(name + "_0"), programScope.HasReference(name + "_0")})
		}
	}
	for _, m := range scopeDirective.FindAllStringSubmatch(source, -1) {
		rest := strings.Fields(m[2])
		index, _ := strconv.Atoi(rest[0])
		scope := scopes[index]
		if m[1] == "uid" {
			ops = append(ops, []any{"uid", scope.GenerateUid(rest[1])})
		} else {
			scope.Rename(rest[1], rest[2])
			ops = append(ops, []any{"rename", rest[1], astSHA256(file.AST), stringList(scope.Bindings.Keys())})
		}
	}
	result.Set("ops", ops)
	after, _ := collectTestScopes(program)
	result.Set("after", dumpTestScopes(after))
	return result
}

// scopeDump runs what the recorder's plugin runs: @babel/core's File, then
// the dump at the Program visitor of the plugin traversal.
func scopeDump(ast *Node, source string) *Object {
	var out *Object
	file, err := NewFile(ast, source)
	if err == nil {
		err = CatchTraverseError(func() {
			file.Traverse(NewVisitor().Enter("Program", func(p *NodePath, _ any) {
				if out == nil {
					out = dumpTestFile(file, source)
				}
			}), nil)
		})
	}
	if err != nil {
		return NewObject("error", err.Error())
	}
	return out
}

func TestScope_matches_babel_traverse_for_the_corpus(t *testing.T) {
	groups := scopeCorpus(t)
	var matched, failed, skipped, differences int
	for group, sources := range groups {
		var records []scopeRecord
		loadJSONFile(t, filepath.Join("testdata/scope", group+".json"), &records)
		want := map[string]scopeRecord{}
		for _, r := range records {
			want[r.Name] = r
		}
		for _, s := range sources {
			rec, ok := want[s.Name]
			if !ok {
				t.Errorf("%s: no recording; run generate/record-babel-scope.js", s.Name)
				continue
			}
			if rec.SHA256 == nil {
				continue
			}
			if strings.Contains(s.Name, "/difference-") {
				// The AST of these files differs from the parser's on
				// purpose (see their test), and the dump includes the
				// hash of the AST after a rename.
				differences++
				continue
			}
			ast, err := scopeTestAST(s)
			if err != nil {
				var pe *ParseError
				if errors.As(err, &pe) {
					skipped++
					continue
				}
				t.Errorf("%s: %v", s.Name, err)
				continue
			}
			sum, text := canonicalSHA256(scopeDump(ast, s.Source))
			if sum != *rec.SHA256 {
				failed++
				if failed <= 20 {
					t.Errorf("%s: the scope dump differs: %s", s.Name, oracleDiff("BABEL_SCOPE_ORACLE", s.Name+".scope", text))
				}
				continue
			}
			matched++
		}
	}
	t.Logf("scope dumps: %d matched, %d failed, %d skipped (Parse rejected a file that the recording parsed), %d documented AST differences", matched, failed, skipped, differences)
}
