// Cases written for the Go port of prefer-each,
// prefer-ending-with-an-expect, prefer-expect-assertions,
// prefer-hooks-on-top, prefer-lowercase-title, prefer-todo, require-hook
// and require-top-level-describe, for branches the plugin's tests do not
// cover: titles with escape sequences, characters whose lowercase has
// two characters and characters outside the Basic Multilingual Plane,
// callees without a name, numbers that are not integers, a test nested
// in another test, computed members, imported aliases and the plural of
// the describe limit. Recorded by generate/extract-jest-rule-cases.js in
// testdata/extra; each export of this module is the cases of one rule.
'use strict';

module.exports = {
	'prefer-each': {
		valid: [
			"test('a', () => { for (const x of [1, 2]) { expect(x).toBe(x); } });",
		],
		invalid: [
			"for (const x of [1, 2]) { describe('a', () => { beforeEach(() => {}); }); } for (const k in o) { it('b', () => {}); }",
			"describe('a', () => { for (let i = 0; i < 2; i++) { test('b', () => {}); test('c', () => {}); } });",
		],
	},
	'prefer-ending-with-an-expect': {
		valid: [
			{code: "test('a', () => { (a || b)(); });", options: [{assertFunctionNames: ['nul*']}]},
			{code: "test('a', async () => { await request.get().expect(200); });", options: [{assertFunctionNames: ['request.**.expect']}]},
		],
		invalid: [
			"test('a', () => { (a || b)(); });",
			"test('a', function () { expect(1).toBe(1); return; });",
			{code: "check('a', () => {});", options: [{additionalTestBlockFunctions: ['check']}]},
		],
	},
	'prefer-expect-assertions': {
		valid: [
			"test('a', () => { expect.assertions(2.0); expect(1).toBe(1); });",
			"test('a', async () => expect.hasAssertions());",
		],
		invalid: [
			"test('a', () => { expect.assertions(-0); expect(1).toBe(1); });",
			"test('a', () => { expect.assertions(1.5); expect(1).toBe(1); });",
			"test('a', () => { expect.assertions(1n); expect(1).toBe(1); });",
			"test('a', () => { expect.assertions(); expect.assertions(1, 2,); });",
			"test('a', () => { expect.hasAssertions(1, 2); });",
			// The exit of the nested test leaves the rule's count of
			// functions at one, which upstream then looks for a block of.
			"test('a', () => { test('b', () => {}); }); test(expect.hasAssertions(), () => {});",
		],
	},
	'prefer-hooks-on-top': {
		valid: [
			"beforeAll(() => {}); describe('a', () => { beforeEach(() => {}); it('b', () => {}); });",
		],
		invalid: [
			"it('a', () => {}); describe('b', () => { afterEach(() => {}); test('c', () => { beforeEach(() => {}); }); afterAll(() => {}); }); beforeAll(() => {});",
		],
	},
	'prefer-lowercase-title': {
		valid: [
			"test('\\u{1D400}bc', () => {});",
			"test('𝐀bc', () => {});",
			"test('', () => {});",
			"test('123', () => {});",
		],
		invalid: [
			"test('It\\'s \\\"quoted\\\"\\n', () => {});",
			"describe(\"\\u0041bc \\t\", () => {});",
			"test('\\x41bc', () => {});",
			"test('\\\nAbc', () => {});",
			"test('\\Abc', () => {});",
			"test('İstanbul', () => {});",
			"test('Σ', () => {});",
			"test(`Foo\\n${''}`, () => {}); test(`Bar\\n`, () => {});",
			{code: "import { it as check } from '@jest/globals'; check('Foo', () => {});"},
		],
	},
	'prefer-todo': {
		valid: [
			"it.only('a');",
			"fit('a', () => {});",
			"test(name, () => {});",
		],
		invalid: [
			"test['skip']('a', () => {}); test.skip(`b`);",
			"import { test as t } from '@jest/globals'; t('a', function () {}); t('b');",
			"it('a', /* c */ () => {}, 5);",
		],
	},
	'require-hook': {
		valid: [
			"let a = null, b = undefined, c;",
			"jest.useFakeTimers(); jest.x.y();",
			{code: "''(); a.b();", options: [{allowedFunctionCalls: ['', 'a.b']}]},
		],
		invalid: [
			"let a = null, b = 1; var c = undefined, d = void 0; (a || b)(); ''();",
			"describe('a', function () { setup(); describe('b', () => { let x = 1; }); describe('c', () => 1); });",
		],
	},
	'require-top-level-describe': {
		valid: [],
		invalid: [
			{code: "describe('a', () => { describe('b', () => {}); }); describe('c', () => {}); describe('d', () => {});", options: [{maxNumberOfTopLevelDescribes: 1}]},
			{code: "describe('a', () => {}); describe('b', () => {}); describe('c', () => {});", options: [{maxNumberOfTopLevelDescribes: 1.5}]},
			{code: "test('a', () => {}); afterEach(() => {}); describe.each([1])('b', () => { it('c', () => {}); }); it.todo('d');"},
		],
	},
};
