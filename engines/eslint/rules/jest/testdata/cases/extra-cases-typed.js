// Cases written for the Go port of the eslint-plugin-jest rules that
// require type information (unbound-method, no-unnecessary-assertion,
// valid-expect-with-promise, no-error-equal), for branches the plugin's tests do not
// cover: a JavaScript file parsed by @babel/eslint-parser, which gives no
// program, so that the rules throw typescript-eslint's error; expect calls
// without an argument or with a spread argument; enum members for
// toBeNaN; thenables whose `then` takes a rest parameter; and jest.mocked
// named by a string. The TypeScript cases are files of
// testdata/typed/fixtures with its tsconfig.json, as the plugin's tests
// lint them. generate/extract-jest-rule-cases.js records what the
// installed plugin reports for them in testdata/extra (the TypeScript
// cases in testdata/extra/typescript); each export of this module is the
// cases of one rule.
'use strict';

const path = require('node:path');

const fixtures = path.join(__dirname, '..', 'typed', 'fixtures');
// tryResolve is the extractor's resolution of a package from the
// installed node_modules folder.
const typed = (code, options) => ({
	code,
	options,
	filename: path.join(fixtures, 'file.ts'),
	parser: globalThis.tryResolve('@typescript-eslint/parser'),
	parserOptions: {sourceType: 'module', tsconfigRootDir: fixtures, project: './tsconfig.json'},
});

module.exports = {
	'no-error-equal': {
		valid: [],
		invalid: [
			'expect(new Error()).toEqual(e);',
			// The type of the spread argument is that of the array's
			// elements.
			typed("expect().toEqual(new Error('a'));\nexpect(...[new Error('a')]).toEqual(1);\nexpect(new Error('a')).toBe(e);\nexpect.toEqual(new Error('a'));"),
			typed("class MyError extends TypeError {}\nexpect(new MyError('a')).toStrictEqual(e);\nexpect(Math.random() > 0.5 ? new RangeError() : new SyntaxError()).not.toEqual(e);\nexpect(new Error() as Error | undefined).resolves['toEqual'](e);"),
		],
	},
	'unbound-method': {
		valid: [
			'expect(a.b).toBe(c);',
			typed("class A { m() {} }\nconst a = new A();\njest['mocked'](a.m);\njest[`mocked`](a.m).mockReturnValue(1);"),
		],
		invalid: [
			typed("class A { m() {} }\nconst a = new A();\nexpect(a.m).toThrowErrorMatchingInlineSnapshot();\nexpect(a.m).not['toThrow']();\nconst f = jest.fn(a.m);"),
		],
	},
	'no-unnecessary-assertion': {
		valid: [
			'expect(a).toBeNull();',
			typed('expect().toBeNull();\nexpect().toBeNaN();'),
			typed('declare const a: number[];\nexpect(...a).toBeUndefined();'),
		],
		invalid: [
			typed('enum E { A, B = 2 }\nenum S { A = "a" }\nexpect(E.A).toBeNaN();\nexpect(S.A).toBeNaN();\nexpect(E.B).not.toBeNull();'),
			typed('declare const a: string[];\nexpect(...a).toBeNull();'),
		],
	},
	'valid-expect-with-promise': {
		valid: [
			'expect(a).resolves.toBe(1);',
			typed('expect().toBe(1);\nexpect().resolves.toBe(1);'),
		],
		invalid: [
			typed('declare const t: { then(...args: Array<(v: unknown) => void>): void };\nexpect(t).toBe(1);\nexpect(t).resolves.toBe(1);', [{checkThenables: true}]),
			typed('declare const t: { then(a: (v: unknown) => void, b: ((e: unknown) => void) | string): void };\nexpect(t).toBe(1);\nexpect(t).resolves.toBe(1);', [{checkThenables: true}]),
			typed('declare const p: Promise<number> | number;\nexpect(p).toBe(1);\nexpect(p).rejects.not.toBe(1);'),
		],
	},
};
