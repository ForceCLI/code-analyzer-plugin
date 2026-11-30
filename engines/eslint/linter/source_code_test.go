package linter

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// sourceCodeCase is a call of a SourceCode method in ESLint's SourceCode
// tests, recorded by generate/extract-source-code-cases.js.
type sourceCodeCase struct {
	Test       string          `json:"test"`
	Code       string          `json:"code"`
	SourceType string          `json:"sourceType"`
	JSX        bool            `json:"jsx"`
	Method     string          `json:"method"`
	Args       []recordedValue `json:"args"`
	Result     json.RawMessage `json:"result"`
	Error      *string         `json:"error"`
}

type recordedValue struct {
	Undefined bool            `json:"undefined"`
	Value     any             `json:"value"`
	List      []recordedValue `json:"list"`
	Token     *int            `json:"token"`
	Comment   *int            `json:"comment"`
	Node      *string         `json:"node"`
	Range     *[2]int         `json:"range"`
	Object    json.RawMessage `json:"object"`
}

// nodePaths returns the property path of every node below root, such as
// "body.0.expression", as the extraction scripts write them.
func nodePaths(root ast.Node) map[ast.Node]string {
	result := map[ast.Node]string{root: ""}
	var walk func(n ast.Node, prefix string)
	walk = func(n ast.Node, prefix string) {
		for _, key := range ast.TSESTreeVisitorKeys[n.Type()] {
			v, _ := n.Prop(key)
			switch v := v.(type) {
			case ast.Node:
				if v != nil && !jsvalue.IsNullish(v) {
					p := prefix + key
					result[v] = p
					walk(v, p+".")
				}
			case []ast.Node:
				for i, c := range v {
					if c != nil {
						p := prefix + key + "." + strconv.Itoa(i)
						result[c] = p
						walk(c, p+".")
					}
				}
			}
		}
	}
	walk(root, "")
	return result
}

func TestSourceCode_matches_eslint_source_code_tests(t *testing.T) {
	data, err := os.ReadFile("testdata/source_code_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []sourceCodeCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	type parsed struct {
		sc    *SourceCode
		paths map[ast.Node]string
	}
	sources := map[string]*parsed{}
	for i, c := range cases {
		t.Run(strconv.Itoa(i)+" "+c.Test, func(t *testing.T) {
			key := c.Code + "\x00" + c.SourceType + strconv.FormatBool(c.JSX)
			p := sources[key]
			if p == nil {
				sourceType := c.SourceType
				if sourceType != "module" {
					sourceType = "script"
				}
				program, perr := Parse(c.Code, estree.Options{Flavor: estree.FlavorESTree, SourceType: sourceType, JSX: c.JSX})
				if perr != nil {
					t.Skipf("skyfire does not parse %q: %v", c.Code, perr)
				}
				sc := NewSourceCode(c.Code, program, SourceCodeOptions{Flavor: estree.FlavorESTree})
				p = &parsed{sc: sc, paths: nodePaths(program)}
				sources[key] = p
			}
			sc := p.sc
			arg := func(i int) recordedValue {
				if i < len(c.Args) {
					return c.Args[i]
				}
				return recordedValue{Undefined: true}
			}
			ranged := func(v recordedValue) Ranged {
				switch {
				case v.Token != nil:
					return sc.Tokens()[*v.Token]
				case v.Comment != nil:
					return sc.GetAllComments()[*v.Comment]
				case v.Node != nil:
					return resolveNodePath(sc.AST, *v.Node)
				case v.Range != nil:
					return rangeOnly{ast.Range(*v.Range)}
				}
				return nil
			}
			number := func(v recordedValue) int {
				f, _ := v.Value.(float64)
				return int(f)
			}
			describeToken := func(tok *Token) any {
				for i, x := range sc.Tokens() {
					if x == tok {
						return map[string]any{"token": i, "tokenValue": tok.Value}
					}
				}
				for i, x := range sc.GetAllComments() {
					if x == tok {
						return map[string]any{"comment": i, "tokenValue": tok.Value}
					}
				}
				return nil
			}
			var got any
			var panicked any
			func() {
				defer func() { panicked = recover() }()
				switch c.Method {
				case "isSpaceBetween":
					got = map[string]any{"value": sc.IsSpaceBetween(ranged(arg(0)), ranged(arg(1)))}
				case "isSpaceBetweenTokens":
					got = map[string]any{"value": sc.IsSpaceBetweenTokens(ranged(arg(0)), ranged(arg(1)))}
				case "getLocFromIndex":
					pos := sc.GetLocFromIndex(number(arg(0)))
					got = map[string]any{"object": map[string]any{"line": pos.Line, "column": pos.Column}}
				case "getIndexFromLoc":
					var loc struct{ Line, Column int }
					json.Unmarshal(arg(0).Object, &loc)
					got = map[string]any{"value": sc.GetIndexFromLoc(ast.Position{Line: loc.Line, Column: loc.Column})}
				case "getText":
					var node Ranged
					if !arg(0).Undefined {
						node = ranged(arg(0))
					}
					got = map[string]any{"value": sc.GetText(node, number(arg(1)), number(arg(2)))}
				case "getNodeByRangeIndex":
					n := sc.GetNodeByRangeIndex(number(arg(0)))
					if n == nil {
						got = map[string]any{"value": nil}
					} else {
						got = map[string]any{"node": p.paths[n]}
					}
				case "getLines":
					var list []any
					for _, l := range sc.GetLines() {
						list = append(list, map[string]any{"value": l})
					}
					got = map[string]any{"list": list}
				case "getAllComments", "getInlineConfigNodes":
					comments := sc.GetAllComments()
					if c.Method == "getInlineConfigNodes" {
						comments = sc.GetInlineConfigNodes()
					}
					list := []any{}
					for _, tok := range comments {
						list = append(list, describeToken(tok))
					}
					got = map[string]any{"list": list}
				case "getDisableDirectives":
					directives, problems := sc.GetDisableDirectives()
					dirs := []any{}
					for _, d := range directives {
						dirs = append(dirs, map[string]any{"type": d.Type, "node": map[string]any{"range": d.Node.Range}, "value": d.Value, "justification": d.Justification})
					}
					probs := []any{}
					for _, pr := range problems {
						probs = append(probs, map[string]any{"ruleId": nil, "message": pr.Message, "loc": pr.Loc})
					}
					got = map[string]any{"object": map[string]any{"problems": probs, "directives": dirs}}
				default:
					t.Skipf("method %s", c.Method)
				}
			}()
			if c.Error != nil {
				if panicked == nil {
					t.Errorf("no error; ESLint: %s", *c.Error)
				}
				return
			}
			if panicked != nil {
				t.Fatalf("panic: %v", panicked)
			}
			gotJSON, _ := json.Marshal(got)
			var gotAny any
			json.Unmarshal(gotJSON, &gotAny)
			gotJSON, _ = json.Marshal(gotAny)
			var wantAny any
			json.Unmarshal(c.Result, &wantAny)
			wantJSON, _ := json.Marshal(wantAny)
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("%s(%s) on %q:\n got %s\nwant %s", c.Method, strings.TrimSpace(string(mustJSON(c.Args))), c.Code, gotJSON, wantJSON)
			}
		})
	}
}

func mustJSON(v any) []byte {
	data, _ := json.Marshal(v)
	return data
}

// The token store holds the tokens of the tree, as ESLint's holds the
// objects of ast.tokens, rather than a copy of each.
func TestNewSourceCode_holds_the_tokens_of_the_tree(t *testing.T) {
	program, err := estree.Parse("var a = /x/g; a += 1;", estree.Options{Flavor: estree.FlavorESTree})
	if err != nil {
		t.Fatal(err)
	}
	sc := NewSourceCode("var a = /x/g; a += 1;", program, SourceCodeOptions{})
	tokens := sc.GetTokens(program)
	if len(tokens) != len(program.Tokens) || len(tokens) == 0 {
		t.Fatalf("%d tokens, the tree has %d", len(tokens), len(program.Tokens))
	}
	for i, token := range tokens {
		if token != (*Token)(&program.Tokens[i]) {
			t.Errorf("token %d (%q) is not the tree's token", i, token.Value)
		}
	}
	if tokens[3].Regex == nil || tokens[3].Regex.Flags != "g" {
		t.Errorf("token 3 = %+v, want the regular expression", tokens[3])
	}
}
