package linter

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// tokenStoreCase is a call of a TokenStore method in ESLint's token store
// tests, recorded by generate/extract-token-store-cases.js.
type tokenStoreCase struct {
	Test   string            `json:"test"`
	Code   string            `json:"code"`
	Method string            `json:"method"`
	Args   []json.RawMessage `json:"args"`
	Result json.RawMessage   `json:"result"`
}

type recordedArg struct {
	Filter    *string         `json:"filter"`
	Undefined bool            `json:"undefined"`
	Value     *float64        `json:"value"`
	Token     *int            `json:"token"`
	Comment   *int            `json:"comment"`
	Node      *string         `json:"node"`
	Range     *[2]int         `json:"range"`
	Options   map[string]any  `json:"options"`
	raw       json.RawMessage `json:"-"`
}

type recordedToken struct {
	Type  string `json:"type"`
	Value string `json:"value"`
	Range [2]int `json:"range"`
}

type rangeOnly struct{ r ast.Range }

func (r rangeOnly) GetRange() ast.Range { return r.r }

// tokenFilters are the filters of the tests, by their JavaScript source.
func tokenFilters(t *testing.T) map[string]func(*Token) bool {
	return map[string]func(*Token) bool{
		`t => t.type !== "Identifier"`:    func(tok *Token) bool { return tok.Type != "Identifier" },
		`t => t.type !== "Punctuator"`:    func(tok *Token) bool { return tok.Type != "Punctuator" },
		`t => t.type === "Identifier"`:    func(tok *Token) bool { return tok.Type == "Identifier" },
		`t => t.type.startsWith("Block")`: func(tok *Token) bool { return strings.HasPrefix(tok.Type, "Block") },
		`t => t.value !== "="`:            func(tok *Token) bool { return tok.Value != "=" },
		`t => t.value !== "a"`:            func(tok *Token) bool { return tok.Value != "a" },
		`t => t.value !== "answer"`:       func(tok *Token) bool { return tok.Value != "answer" },
		`t => t.value !== "b"`:            func(tok *Token) bool { return tok.Value != "b" },
		"function isCommentToken(token) {\n    return [\"Block\", \"Line\", \"Shebang\"].includes(token.type)\n}": (*Token).IsComment,
	}
}

func resolveNodePath(root ast.Node, path string) ast.Node {
	var current any = root
	if path == "" {
		return root
	}
	for _, key := range strings.Split(path, ".") {
		if i, err := strconv.Atoi(key); err == nil {
			current = current.([]ast.Node)[i]
			continue
		}
		current, _ = current.(ast.Node).Prop(key)
	}
	return current.(ast.Node)
}

func TestTokenStore_matches_eslint_token_store_tests(t *testing.T) {
	data, err := os.ReadFile("testdata/token_store_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []tokenStoreCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	filters := tokenFilters(t)
	stores := map[string]*SourceCode{}
	for i, c := range cases {
		sc := stores[c.Code]
		if sc == nil {
			program, perr := Parse(c.Code, estree.Options{Flavor: estree.FlavorESTree, SourceType: "script"})
			if perr != nil {
				t.Fatalf("parse %q: %v", c.Code, perr)
			}
			sc = NewSourceCode(c.Code, program, SourceCodeOptions{Flavor: estree.FlavorESTree})
			stores[c.Code] = sc
		}
		name := strconv.Itoa(i) + " " + c.Test
		t.Run(name, func(t *testing.T) {
			var args []recordedArg
			for _, raw := range c.Args {
				var a recordedArg
				if err := json.Unmarshal(raw, &a); err != nil {
					t.Fatal(err)
				}
				args = append(args, a)
			}
			filterOf := func(source string) func(*Token) bool {
				if strings.Contains(source, "Unexpected call to filter callback") {
					return func(*Token) bool {
						t.Error("Unexpected call to filter callback")
						return false
					}
				}
				f, ok := filters[source]
				if !ok {
					t.Fatalf("no filter for %q", source)
				}
				return f
			}
			ranged := func(a recordedArg) Ranged {
				switch {
				case a.Token != nil:
					return sc.Tokens()[*a.Token]
				case a.Comment != nil:
					return sc.GetAllComments()[*a.Comment]
				case a.Node != nil:
					return resolveNodePath(sc.AST, *a.Node)
				case a.Range != nil:
					return rangeOnly{ast.Range(*a.Range)}
				}
				t.Fatalf("argument %+v is not a node or token", a)
				return nil
			}
			// options converts an argument that ESLint takes as a number
			// (skip or count), a filter or an options object.
			options := func(a recordedArg, number func(int) CursorOption) []CursorOption {
				switch {
				case a.Value != nil:
					return []CursorOption{number(int(*a.Value))}
				case a.Filter != nil:
					return []CursorOption{Filter(filterOf(*a.Filter))}
				case a.Options != nil:
					var opts []CursorOption
					for k, v := range a.Options {
						switch k {
						case "includeComments":
							if v == true {
								opts = append(opts, IncludeComments())
							}
						case "skip":
							opts = append(opts, Skip(int(v.(float64))))
						case "count":
							opts = append(opts, Count(int(v.(float64))))
						case "filter":
							opts = append(opts, Filter(filterOf(v.(map[string]any)["filter"].(string))))
						default:
							t.Fatalf("unknown option %s", k)
						}
					}
					return opts
				}
				return nil
			}
			arg := func(i int) recordedArg {
				if i < len(args) {
					return args[i]
				}
				return recordedArg{Undefined: true}
			}
			isNumberOrUndefined := func(a recordedArg) bool { return a.Value != nil || a.Undefined }
			number := func(a recordedArg) int {
				if a.Value != nil {
					return int(*a.Value)
				}
				return 0
			}

			var result any
			switch c.Method {
			case "getTokens":
				if len(args) == 1 || (arg(1).Undefined && arg(2).Undefined) {
					result = sc.GetTokens(ranged(args[0]))
				} else if isNumberOrUndefined(arg(1)) {
					result = sc.GetTokensPadded(ranged(args[0]), number(arg(1)), number(arg(2)))
				} else {
					result = sc.GetTokens(ranged(args[0]), options(arg(1), Count)...)
				}
			case "getTokensBetween":
				if arg(2).Undefined {
					result = sc.GetTokensBetween(ranged(args[0]), ranged(args[1]))
				} else if arg(2).Value != nil {
					result = sc.GetTokensBetweenPadded(ranged(args[0]), ranged(args[1]), number(arg(2)))
				} else {
					result = sc.GetTokensBetween(ranged(args[0]), ranged(args[1]), options(arg(2), Count)...)
				}
			case "getFirstToken":
				result = sc.GetFirstToken(ranged(args[0]), options(arg(1), Skip)...)
			case "getLastToken":
				result = sc.GetLastToken(ranged(args[0]), options(arg(1), Skip)...)
			case "getTokenBefore":
				result = sc.GetTokenBefore(ranged(args[0]), options(arg(1), Skip)...)
			case "getTokenAfter":
				result = sc.GetTokenAfter(ranged(args[0]), options(arg(1), Skip)...)
			case "getFirstTokenBetween":
				result = sc.GetFirstTokenBetween(ranged(args[0]), ranged(args[1]), options(arg(2), Skip)...)
			case "getLastTokenBetween":
				result = sc.GetLastTokenBetween(ranged(args[0]), ranged(args[1]), options(arg(2), Skip)...)
			case "getFirstTokens":
				result = sc.GetFirstTokens(ranged(args[0]), options(arg(1), Count)...)
			case "getLastTokens":
				result = sc.GetLastTokens(ranged(args[0]), options(arg(1), Count)...)
			case "getTokensBefore":
				result = sc.GetTokensBefore(ranged(args[0]), options(arg(1), Count)...)
			case "getTokensAfter":
				result = sc.GetTokensAfter(ranged(args[0]), options(arg(1), Count)...)
			case "getFirstTokensBetween":
				result = sc.GetFirstTokensBetween(ranged(args[0]), ranged(args[1]), options(arg(2), Count)...)
			case "getLastTokensBetween":
				result = sc.GetLastTokensBetween(ranged(args[0]), ranged(args[1]), options(arg(2), Count)...)
			case "getTokenOrCommentBefore":
				result = sc.GetTokenOrCommentBefore(ranged(args[0]), number(arg(1)))
			case "getTokenOrCommentAfter":
				result = sc.GetTokenOrCommentAfter(ranged(args[0]), number(arg(1)))
			case "getTokenByRangeStart":
				result = sc.GetTokenByRangeStart(number(args[0]), options(arg(1), Skip)...)
			case "commentsExistBetween":
				result = sc.CommentsExistBetween(ranged(args[0]), ranged(args[1]))
			case "getCommentsBefore":
				result = sc.GetCommentsBefore(ranged(args[0]))
			case "getCommentsAfter":
				result = sc.GetCommentsAfter(ranged(args[0]))
			case "getCommentsInside":
				result = sc.GetCommentsInside(ranged(args[0]))
			default:
				t.Fatalf("unknown method %s", c.Method)
			}
			checkTokenResult(t, c, result)
		})
	}
}

func checkTokenResult(t *testing.T, c tokenStoreCase, result any) {
	t.Helper()
	describe := func(tok *Token) *recordedToken {
		if tok == nil {
			return nil
		}
		return &recordedToken{Type: tok.Type, Value: tok.Value, Range: tok.Range}
	}
	var got any
	switch r := result.(type) {
	case bool:
		got = r
	case *Token:
		got = describe(r)
	case []*Token:
		list := []*recordedToken{}
		for _, tok := range r {
			list = append(list, describe(tok))
		}
		got = list
	}
	gotJSON, _ := json.Marshal(got)
	var want, have any
	json.Unmarshal(c.Result, &want)
	json.Unmarshal(gotJSON, &have)
	wantJSON, _ := json.Marshal(want)
	haveJSON, _ := json.Marshal(have)
	if string(wantJSON) != string(haveJSON) {
		t.Errorf("%s(%s) on %q:\n got %s\nwant %s", c.Method, c.Args, c.Code, haveJSON, wantJSON)
	}
}
