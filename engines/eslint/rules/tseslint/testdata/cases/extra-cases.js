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
};
