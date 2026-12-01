// Cases written for this port, recorded with
// generate/extract-tseslint-rule-cases.js "<rule>:<this file>".
'use strict';

module.exports = {
	'consistent-type-imports': {
		valid: [],
		invalid: [
			// Upstream keeps the imports of each source in a plain object, so a
			// source named like an Object.prototype property throws.
			"import Foo from 'toString';\nlet x: Foo;",
			"import { Foo } from '__proto__';\nlet x: Foo;",
			"import Foo from 'constructor';\nlet x: Foo;",
			"import Foo from 'foo';\nlet x: Foo;",
		],
	},
	'only-throw-error': {
		valid: [
			// Upstream's isRethrownError requires a variable for every thrown
			// identifier (nullThrows), so a name that no scope declares
			// throws.
			'throw foo;',
			'function f() { throw bar; }',
		],
		invalid: [
			"declare const s: string;\nthrow s;",
		],
	},
	'no-unsafe-type-assertion': {
		valid: [],
		invalid: [
			// typeof import(...) is a TSTypeQuery around a TSImportType, which
			// typescript-estree creates from one TypeScript node.
			"const m = require('./class') as typeof import('./class');",
			"declare const a: unknown;\nconst b = a as typeof import('./class').Reducable;",
		],
	},
	// The fixture project's tsconfig.json names the types of node, which the
	// fixtures folder does not have, so console is not declared and the
	// upstream cases of no-confusing-void-expression that call console.log
	// report nothing. These are those cases with console declared.
	'no-confusing-void-expression': (() => {
		const declaration = 'declare const console: { log(...data: unknown[]): void; error(...data: unknown[]): void; warn(...data: unknown[]): void; info(...data: unknown[]): void };\n';
		const recorded = require('../no-confusing-void-expression.json').cases.filter(c => c.code.includes('console'));
		const toCase = c => ({code: declaration + c.code, options: c.options, filename: c.filename});
		return {
			valid: recorded.filter(c => c.valid).map(toCase),
			invalid: recorded.filter(c => !c.valid).map(toCase),
		};
	})(),
	'prefer-optional-chain': {
		valid: [],
		invalid: [
			// Upstream removes the closing parentheses after the chain at their
			// offsets in the file from the text of the logical expression, and
			// slices that text at the end of the chain, also an offset in the
			// file, which is wrong when the expression does not start the file.
			'foo && (foo.bar && baz);',
			'let a;\nfoo && (foo.bar && baz);',
			'let a;\nfoo && (((foo.bar && baz)));',
			'let a;\nfoo && (foo.bar && (foo.bar as any).baz);',
		],
	},
	'no-redundant-type-constituents': {
		valid: [],
		invalid: [
			// The literals of a union that a type reference names, and the
			// order of the reports, follow the order of the union's
			// constituents, which differs between TypeScript 5.9 and 7.
			"type A = 'b' | 'a';\ntype B = A | string;",
			"type A = 3 | 1 | 2;\ntype B = A & number;",
			"type A = 1 | 'x' | true | 2n;\ntype B = A | number | string | boolean | bigint;",
			// Literal and primitive types that a type reference names.
			"type A = 0n;\ntype B = A | bigint;",
			"type A = Missing;\ntype B = A | string;",
			"type A = false | 1;\ntype B = A | boolean;",
		],
	},
	'use-unknown-in-catch-callback-variable': {
		valid: [
			// Upstream reads the flags of the first element of an empty rest
			// tuple and throws.
			'declare const p: Promise<void>;\np.catch((...args: []) => {});',
		],
		invalid: [
			'declare const p: Promise<void>;\np.catch((...args: [e?: string]) => {});',
		],
	},
	'no-deprecated': {
		// TypeScript 7 has no Symbol.getJsDocTags; the port gathers the tags
		// as TypeScript 5.9's language service does (typeutil/jsdoc.go).
		valid: [
			// Only the last JSDoc comment of a declaration gives its tags.
			'/** @deprecated */\n/** Other. */\nfunction a() {}\na();',
			// The import of import.meta and the new of new.target have no
			// TypeScript node of their own.
			'const u = import.meta.url;',
			'function F() {\n  return new.target;\n}',
		],
		invalid: [
			// The class is its own base; TypeScript 5.9 gives an accessor no
			// tags while it computes them, which ends the search for
			// inherited tags.
			'class Foo implements Foo {\n  /** @deprecated @inheritDoc */\n  get bar(): number {\n    return 42;\n  }\n  baz(): number {\n    return this.bar;\n  }\n}',
			'/** @deprecated Use {@link b} instead. */\nfunction a() {}\nfunction b() {}\na();',
			'/** @deprecated Use {@link missing} or {@link b|the b function} or {@link https://example.com|site} or {@link b text}. */\nfunction a() {}\nfunction b() {}\na();',
			'/** @deprecated Use {@linkcode b()} or {@linkplain missing()}. */\nfunction a() {}\nfunction b() {}\na();',
			'/**\n * @deprecated First line.\n *   Second line.\n */\nconst a = 1;\na;',
			'interface A {\n  /** @deprecated Base reason. */\n  m(): void;\n}\nclass B implements A {\n  m(): void {}\n}\nnew B().m();',
			'class A {\n  /** @deprecated Base getter. */\n  get x(): number {\n    return 1;\n  }\n  set x(v: number) {}\n}\nclass B extends A {\n  override get x(): number {\n    return 2;\n  }\n}\nnew B().x;',
			'class A {\n  /** @deprecated Static. */\n  static s(): void {}\n}\nclass B extends A {\n  static override s(): void {}\n}\nB.s();',
			'/** @deprecated NS. */\nnamespace A.B {\n  export const c = 1;\n}\nA.B.c;',
			'const o = {\n  /** @deprecated Prop. */\n  p: 1,\n};\no.p;\nconst { p } = o;',
		],
	},
	'consistent-type-exports': {
		// Upstream resolves the module of `export *` with
		// ts.resolveModuleName; the port takes the module the checker
		// resolved, which must be a source file of the program.
		valid: [
			"declare module 'ambient-types' {\n  export type T = 1;\n}\nexport * from 'ambient-types';",
			"export * from './consistent-type-exports/missing';",
		],
		invalid: [
			"export * from './consistent-type-exports/type-only-exports';",
		],
	},
	'prefer-string-starts-ends-with': {
		valid: [
			// With the v flag, \p{L} is a property escape; upstream parses
			// the pattern of a v-flag expression without unicode mode, where
			// it is the characters p{L}.
			"declare const s: string;\n/^\\p{L}a/v.test(s);",
			"declare const s: string;\ns.match(/a\\p{L}$/v) === null;",
			"declare const s: string;\n/^\\p{L}a/u.test(s);",
		],
		invalid: [
			"declare const s: string;\n/^ab/v.test(s);",
			"declare const s: string;\nnew RegExp('^a/b').test(s);",
		],
	},
	'prefer-destructuring': {
		valid: [
			// The core rule reads the configured options, without this
			// rule's defaultOptions.
			{code: "declare const obj: {x: number};\nlet x: number;\nx = obj.x;", options: [{VariableDeclarator: {array: false}}]},
		],
		invalid: [
			{code: "declare const obj: {x: number};\nconst x = obj.x;", options: [{VariableDeclarator: {array: false, object: true}}]},
		],
	},
	'prefer-find': {
		valid: [
			"declare const a: number[];\na.filter(x => x > 1).at(1n);",
		],
		invalid: [
			"declare const a: number[];\na.filter(x => x > 1).at(0n);",
			"declare const a: number[];\na.filter(x => x > 1).at(undefined);",
			"declare const a: number[];\na.filter(x => x > 1)[-0];",
		],
	},
	'prefer-includes': {
		valid: [
			// The selector of the indexOf check matches a member access that
			// is an argument of the compared call, not its callee.
			"declare const a: string[];\ndeclare function f(x: unknown): number;\nf(a.indexOf) !== -1;",
		],
		invalid: [
			"declare const s: string;\nRegExp('a/b').test(s);",
			"declare const s: string;\n/a\\/b/.test(s);",
		],
	},
	// The deprecated rules. The cases check the order of Intl.Collator,
	// which the port approximates, the allowTypeImports handling of
	// no-restricted-imports and messages that name a variable twice.
	'sort-type-constituents': {
		valid: [
			"type T = 'a' | 'A' | 'b';",
			"type T = 'A' | 'a' | 'b';",
			"type T = 'a9' | 'a10' | 'a100';",
			"type T = T2 | T10;",
		],
		invalid: [
			"type T = 'a10' | 'a9';",
			"type T = 'b' | 'A' | 'a';",
			"type T = 'é' | 'e' | 'f' | 'E';",
			"type T = 'a-b' | 'a_b' | 'ab' | 'a b' | 'a.b' | 'a$b';",
			"type T = _a | $a | a | A;",
			"type T = 'ä' | 'z' | 'a';",
			"type T = '😀' | 'a' | '中' | 'Z';",
			"type T = 'x2' | 'x02' | 'x1';",
			"type T = B | C | A;",
			{code: "type T = 'b' | 'A' | 'a';", options: [{caseSensitive: true}]},
			{code: 'type T = (B | C) & A & (D & E);', options: [{checkUnions: false}]},
			"let x: B | A = null!;",
		],
	},
	'no-restricted-imports': {
		valid: [
			{code: "import type { x } from 'foo';", options: [{paths: ['foo'], patterns: [{group: ['foo'], allowTypeImports: true}]}]},
			{code: "import type { x } from 'Foo/bar';", options: [{patterns: [{group: ['foo/*'], allowTypeImports: true}, {group: ['Foo/*']}]}]},
			{code: "import type { x } from 'foo/bar';", options: [{patterns: [{regex: '^FOO/', allowTypeImports: true}, {group: ['foo/*']}]}]},
			{code: "import type foo = require('foo');", options: [{paths: [{name: 'foo', allowTypeImports: true}]}]},
			{code: "export type * from 'foo';", options: [{paths: [{name: 'foo', allowTypeImports: true}]}]},
		],
		invalid: [
			{code: "import type { x } from 'Foo/bar';", options: [{patterns: [{group: ['foo/*'], caseSensitive: true, allowTypeImports: true}, {group: ['Foo/*']}]}]},
			{code: "import type { x } from 'foo/bar';", options: [{patterns: [{regex: '^FOO/', caseSensitive: true, allowTypeImports: true}, {group: ['foo/*']}]}]},
			{code: "import { type x, y } from 'foo';", options: [{paths: ['foo'], patterns: [{group: ['foo'], allowTypeImports: true}]}]},
			{code: "import foo = require('foo');", options: [{paths: [{name: 'foo', importNames: ['default']}]}]},
			{code: "import foo = require(' foo ');", options: ['foo']},
			{code: "export type * from 'foo';", options: [{patterns: [{group: ['foo'], allowTypeImports: true}]}]},
			{code: "export * from 'foo';", options: [{paths: [{name: 'foo', allowTypeImports: true}]}]},
		],
	},
	'no-loop-func': {
		valid: [
			'for (var i = 0; i < l; i++) { (function () { i; })(); }',
		],
		invalid: [
			'for (var i = 0; i < l; i++) { a.push(function () { return i + i; }); }',
			'for (var i = 0; i < l; i++) { a.push(() => i + j + i); } var j;',
			'for (var i = 0; i < l; i++) { a.push(function f() { f; i; }); }',
		],
	},
	'no-empty-interface': {
		valid: [
			{code: 'interface Bar {}\ninterface Foo extends Bar {}', options: [{allowSingleExtends: true}]},
		],
		invalid: [
			{code: 'declare module "m" {\n  interface Foo extends Bar {}\n}', filename: 'test.d.ts'},
			{code: 'declare namespace N {\n  interface Foo<T> extends Bar<T> {}\n}', filename: 'test.d.ts'},
			{code: 'namespace N {\n  interface Foo extends Bar {}\n}', filename: 'test.d.ts'},
			{code: 'declare module "m" {\n  interface Foo extends Bar {}\n}', filename: 'test.ts'},
			'interface Foo extends Bar, Baz {}',
		],
	},
	'prefer-ts-expect-error': {
		valid: [
			'// @ts-ignored-not\nlet a;',
			'/* foo @ts-ignore */',
		],
		invalid: [
			'// \u00a0@ts-ignore\nlet a;',
			'/*\n * foo\n * @ts-ignore @ts-ignore\n */\nlet a;',
			'/* a\u2028 @ts-ignore */',
			'/// @ts-ignore',
		],
	},
	'no-var-requires': {
		valid: [
			{code: "const a = require('foo/bar');", options: [{allow: ['/bar$']}]},
			'require("a");',
		],
		invalid: [
			"const a = require?.('foo');",
			"const a = require('foo')?.bar;",
			{code: "const a = require(`foo${x}`);", options: [{allow: ['foo']}]},
			"const a = <any>require('foo');",
		],
	},
	'no-type-alias': {
		valid: [],
		invalid: [
			'type T = keyof typeof x | readonly string[] | readonly [];',
			'type T = unique symbol;',
			'type T = asserts;',
			{code: 'type T = A<B> | (new () => C) & D;', options: [{allowAliases: 'in-unions', allowGenerics: 'always'}]},
		],
	},
	'typedef': {
		valid: [],
		invalid: [
			{code: 'for (const [a, b] of c) {}\nfor (const {a} in c) {}\nconst [x] = y;', options: [{arrayDestructuring: true, objectDestructuring: true, variableDeclaration: true}]},
			{code: 'class C { constructor(private a = 1, public b: string = "", readonly [c] = d) {} accessor e = 1; [f] = 2; "g" = 3 }', options: [{parameter: true, memberVariableDeclaration: true}]},
			{code: 'function f({a}: T, [b], ...c) {}\nconst g = ([h]: T) => {};', options: [{parameter: true, arrowParameter: true, arrayDestructuring: true, objectDestructuring: true}]},
			{code: 'interface I { a; [k: string]; "b"; [c] }', options: [{propertyDeclaration: true}]},
		],
	},
};
