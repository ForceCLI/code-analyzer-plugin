package jsnodes

import (
	"fmt"
	"strings"
	"testing"
)

var significant = map[string]bool{
	"FunctionDeclaration": true, "FunctionExpression": true, "ArrowFunctionExpression": true,
	"ClassDeclaration": true, "ClassExpression": true, "ClassMethod": true, "ClassProperty": true,
	"JSXElement": true, "JSXFragment": true, "CallExpression": true, "NewExpression": true,
	"MemberExpression": true, "OptionalMemberExpression": true, "AssignmentExpression": true,
	"VariableDeclaration": true, "ImportDeclaration": true, "ExportNamedDeclaration": true,
	"ExportDefaultDeclaration": true, "ExportAllDeclaration": true, "ReturnStatement": true,
	"ThrowStatement": true, "AwaitExpression": true, "YieldExpression": true,
}

// The expected lists are what @babel/parser 7.29 and @babel/traverse 7.29
// produce with the engine's options: "Type line:column start".
var babelCases = []struct {
	code string
	want []string
}{
	{"a?.b.c(); (a?.b).c; import(\"x\"); new A; super.x", []string{"OptionalMemberExpression 1:0 0", "OptionalMemberExpression 1:0 0", "MemberExpression 1:10 10", "OptionalMemberExpression 1:11 11", "CallExpression 1:20 20", "NewExpression 1:33 33", "MemberExpression 1:40 40"}},
	{"@dec class A {}", []string{"ClassDeclaration 1:0 0"}},
	{"abstract class A { abstract m(): void; x = 1; #y = 2; static { f() } }", []string{"ClassDeclaration 1:0 0", "ClassProperty 1:39 39", "CallExpression 1:63 63"}},
	{"let x = <T,>(a: T) => a", []string{"VariableDeclaration 1:0 0", "ArrowFunctionExpression 1:8 8"}},
	{"a = [b = f()] = c", []string{"AssignmentExpression 1:0 0", "AssignmentExpression 1:4 4", "CallExpression 1:9 9"}},
	{"for ([a = f()] of x);", []string{"CallExpression 1:10 10"}},
	{"class A { constructor(private x = f()) {} }", []string{"ClassDeclaration 1:0 0", "ClassMethod 1:10 10", "CallExpression 1:34 34"}},
	{"x as any; y!.z", []string{"MemberExpression 1:10 10"}},
	{"a<b>(c)", []string{"CallExpression 1:0 0"}},
	{"await f()", []string{"AwaitExpression 1:0 0", "CallExpression 1:6 6"}},
	{"`a${b.c}d`", []string{"MemberExpression 1:4 4"}},
	{"const el = <div a={b.c}>{d()}<></></div>", []string{"VariableDeclaration 1:0 0", "JSXElement 1:11 11", "MemberExpression 1:19 19", "CallExpression 1:25 25", "JSXFragment 1:29 29"}},
	{"new (a().b)()", []string{"NewExpression 1:0 0", "MemberExpression 1:5 5", "CallExpression 1:5 5"}},
	{"class A { constructor(@Inject(X) private x: T, @Inj(Y) y = f(), @Z() z) {} }", []string{"ClassDeclaration 1:0 0", "ClassMethod 1:10 10", "CallExpression 1:23 23", "CallExpression 1:59 59", "CallExpression 1:48 48", "CallExpression 1:65 65"}},
	{"using x = f()", []string{"VariableDeclaration 1:0 0", "CallExpression 1:10 10"}},
	{"let o = { async *[a.b]() {}, get c() { return d() } }", []string{"VariableDeclaration 1:0 0", "MemberExpression 1:18 18", "ReturnStatement 1:39 39", "CallExpression 1:46 46"}},
	{"do { f() } while (g())", []string{"CallExpression 1:5 5", "CallExpression 1:18 18"}},
	{"var [a = f(), {b: [c = g()]}] = h()", []string{"VariableDeclaration 1:0 0", "CallExpression 1:9 9", "CallExpression 1:23 23", "CallExpression 1:32 32"}},
	{"let v = (x: number): string => \"a\"", []string{"VariableDeclaration 1:0 0", "ArrowFunctionExpression 1:8 8"}},
	{"@a.b() @c class X {}", []string{"ClassDeclaration 1:0 0", "CallExpression 1:1 1", "MemberExpression 1:1 1"}},
	{"class A { #m() { return this.#x } static #y = 1; get z(){ return 1 } }", []string{"ClassDeclaration 1:0 0", "ReturnStatement 1:17 17", "MemberExpression 1:24 24", "ClassMethod 1:49 49", "ReturnStatement 1:58 58"}},
	{"function f(){ new.target; import.meta.url }", []string{"FunctionDeclaration 1:0 0", "MemberExpression 1:26 26"}},
	{"const f = async ({a = g()}, [b] = h()) => { await a }", []string{"VariableDeclaration 1:0 0", "ArrowFunctionExpression 1:10 10", "CallExpression 1:22 22", "CallExpression 1:34 34", "AwaitExpression 1:44 44"}},
	{"function* g(){ yield; yield a(); yield* b() }", []string{"FunctionDeclaration 1:0 0", "YieldExpression 1:15 15", "YieldExpression 1:22 22", "CallExpression 1:28 28", "YieldExpression 1:33 33", "CallExpression 1:40 40"}},
	{"enum E { A = 1, B = f() } f(E.A)", []string{"CallExpression 1:20 20", "CallExpression 1:26 26", "MemberExpression 1:28 28"}},
	{"export default class {}", []string{"ExportDefaultDeclaration 1:0 0", "ClassDeclaration 1:15 15"}},
	{"export const a = 1; export async function f(){} export default async function(){}", []string{"ExportNamedDeclaration 1:0 0", "VariableDeclaration 1:7 7", "ExportNamedDeclaration 1:20 20", "FunctionDeclaration 1:27 27", "ExportDefaultDeclaration 1:48 48", "FunctionDeclaration 1:63 63"}},
	{"/* c */ export /* d */ function g(){}", []string{"ExportNamedDeclaration 1:8 8", "FunctionDeclaration 1:23 23"}},
	{"(function () { return 1 })(); (0, foo.bar)(x); (a.b)(); ((a)).b", []string{"CallExpression 1:0 0", "FunctionExpression 1:1 1", "ReturnStatement 1:15 15", "CallExpression 1:30 30", "MemberExpression 1:34 34", "CallExpression 1:47 47", "MemberExpression 1:48 48", "MemberExpression 1:56 56"}},
	{"x && ((p[v] || (p[v] = {}))[e] = 1)", []string{"AssignmentExpression 1:6 6", "MemberExpression 1:6 6", "MemberExpression 1:7 7", "AssignmentExpression 1:16 16", "MemberExpression 1:16 16"}},
	{"(\"a\" + \"b\").split(\"\"); (/re/).test(s); (d.counter++).toString(36)", []string{"CallExpression 1:0 0", "MemberExpression 1:0 0", "CallExpression 1:23 23", "MemberExpression 1:23 23", "CallExpression 1:39 39", "MemberExpression 1:39 39", "MemberExpression 1:40 40"}},
	{"const q = (x as Foo).bar", []string{"VariableDeclaration 1:0 0", "MemberExpression 1:10 10"}},
	{"const runWithService = <A>(effect: A) => effect", []string{"VariableDeclaration 1:0 0", "ArrowFunctionExpression 1:23 23"}},
	{"class B { x = 1; constructor(private c: C) {} b = 2 }", []string{"ClassDeclaration 1:0 0", "ClassProperty 1:10 10", "ClassMethod 1:17 17", "ClassProperty 1:46 46"}},
	{"var s = \"é😀\"; f(s).g", []string{"VariableDeclaration 1:0 0", "MemberExpression 1:15 15", "CallExpression 1:15 15"}},
	{"import x from \"y\"; export * from \"z\"; export * as ns from \"w\"; export { x }\n", []string{"ImportDeclaration 1:0 0", "ExportAllDeclaration 1:19 19", "ExportNamedDeclaration 1:38 38", "ExportNamedDeclaration 1:63 63"}},
}

func TestParse_matches_Babel_node_types_positions_and_order(t *testing.T) {
	for _, c := range babelCases {
		nodes, err := Parse(c.code)
		if err != nil {
			t.Errorf("%q: %v", c.code, err)
			continue
		}
		var got []string
		for _, n := range nodes {
			if significant[n.Type] {
				got = append(got, fmt.Sprintf("%s %d:%d %d", n.Type, n.Line, n.Column, n.Start))
			}
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q:\n got  %q\n want %q", c.code, got, c.want)
		}
	}
}

// These inputs show known differences from Babel, which come from what
// esbuild's AST does not record.
func TestParse_known_differences_from_Babel(t *testing.T) {
	cases := []struct {
		code  string
		babel []string
		want  []string
	}{
		// The end of "y as any" is not known, so the parentheses around it
		// are not found and the call starts at y.
		{"(y as any)(1)", []string{"CallExpression 1:0 0"}, []string{"CallExpression 1:1 1"}},
		// esbuild drops TypeScript-only declarations.
		{"export type T = {}; import type {A} from 'a'; declare const x: T", []string{"ExportNamedDeclaration 1:0 0", "ImportDeclaration 1:20 20", "VariableDeclaration 1:46 46"}, nil},
		// esbuild drops type members, including computed keys.
		{"interface I { [Symbol.iterator](): void }", []string{"MemberExpression 1:15 15"}, nil},
		// esbuild's visit pass removes code it can show is dead.
		{"0 && (module.exports = {})", []string{"AssignmentExpression 1:6 6", "MemberExpression 1:6 6"}, nil},
	}
	for _, c := range cases {
		nodes, err := Parse(c.code)
		if err != nil {
			t.Fatalf("%q: %v", c.code, err)
		}
		var got []string
		for _, n := range nodes {
			if significant[n.Type] {
				got = append(got, fmt.Sprintf("%s %d:%d %d", n.Type, n.Line, n.Column, n.Start))
			}
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q: got %q, want %q (Babel: %q)", c.code, got, c.want, c.babel)
		}
	}
}

func TestParse_reports_syntax_errors_with_a_location(t *testing.T) {
	_, err := Parse("const;;; = ((\n")
	if err == nil || !strings.HasSuffix(err.Error(), ")") || !strings.Contains(err.Error(), "(1:") {
		t.Errorf("err = %v", err)
	}
}
