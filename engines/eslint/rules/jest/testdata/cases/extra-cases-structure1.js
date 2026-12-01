// Cases written for the Go port of consistent-test-it, max-expects,
// no-conditional-in-test, no-hooks, no-duplicate-hooks, no-test-return-statement,
// no-unneeded-async-expect-function and prefer-hooks-in-order, for
// branches the plugin's tests do not cover: options that the rule reads
// from context.options without the rule's defaults, expect calls whose
// head is a member expression, optional chaining, functions declared
// before the test that names them, and nested calls in hooks. Recorded
// by generate/extract-jest-rule-cases.js in testdata/extra; each export
// of this module is the cases of one rule.
'use strict';

module.exports = {
	'consistent-test-it': {
		valid: [
			{code: "describe('a', () => { test('b', () => {}); });", options: [{fn: 'test'}]},
		],
		invalid: [
			{code: "describe('a', () => { it('b', () => {}); xit('c', () => {}); fit('d', () => {}); it.each([1])('e', () => {}); it.only`x`('f', () => {}); });", options: [{fn: 'test'}]},
			{code: "test('a', () => {}); xtest('b', () => {});", options: [{withinDescribe: 'test'}]},
			{code: "import { it as check } from '@jest/globals'; check('a', () => {}); describe('b', () => { check('c', () => {}); });"},
		],
	},
	'max-expects': {
		valid: [
			{code: "test('a', () => { expect.assertions(2); expect.hasAssertions(); expect(1).toBe(1); });", options: [{max: 1}]},
		],
		invalid: [
			{code: "test('a', async () => { await Promise.all([1, 2].map(async (x) => { expect(x).toBe(x); })); expect(1).toBe(1); expect(2).toBe(2); });", options: [{max: 1}]},
			{code: "function helper() { expect(1).toBe(1); expect(2).toBe(2); }", options: [{max: 1}]},
		],
	},
	'no-conditional-in-test': {
		valid: [
			"test('a', () => { const x = a?.b; });",
		],
		invalid: [
			{code: "test('a', () => { const x = a?.b; const y = c?.(); });", options: [{allowOptionalChaining: false}]},
			"it.each([1])('a', (x) => { x ?? 1; });",
		],
	},
	'no-duplicate-hooks': {
		valid: [
			"beforeEach(() => {}); describe('a', () => { beforeEach(() => {}); });",
		],
		invalid: [
			"import { afterAll as after } from '@jest/globals'; after(() => {}); after(() => {}); describe('a', () => { after(() => {}); after(() => {}); }); after(() => {});",
		],
	},
	'no-hooks': {
		valid: [
			{code: "import { beforeEach as setup } from '@jest/globals'; setup(() => {});", options: [{allow: ['beforeEach']}]},
		],
		invalid: [
			{code: "import { afterAll as teardown } from '@jest/globals'; teardown(() => {}); before(() => {}); beforeAll.each(() => {});", options: [{allow: ['beforeEach']}]},
			{code: "setup(() => {});", settings: {jest: {globalAliases: {beforeAll: ['setup']}}}},
		],
	},
	'no-test-return-statement': {
		valid: [
			"test('a', () => expect(1).toBe(1));",
			"test('a', () => { if (x) { return 1; } });",
		],
		invalid: [
			"function check() { return expect(1).toBe(1); } function other() { return 1; } test('a', check); test('b', function () { return 2; });",
		],
	},
	'no-unneeded-async-expect-function': {
		valid: [
			"await expect(async () => { await a(); await b(); }).rejects.toThrow();",
			"await expect(async () => await a()).rejects.toThrow();",
			"await expect(async () => { await a; }).rejects.toThrow();",
		],
		invalid: [
			"await expect(async function () { await a.b(1, /* c */ 2); }).rejects.toThrow();",
			"await expect(async () => { await (x)(); }).resolves.not.toBe(1);",
		],
	},
	'prefer-hooks-in-order': {
		valid: [],
		invalid: [
			// The exit of the nested afterAll call ends the hook for the
			// rule, which then checks the nested beforeAll call.
			"beforeEach(() => { afterAll(() => {}); beforeAll(() => {}); }); afterEach(() => {});",
			"afterAll(() => {}); afterEach(() => {}); beforeAll(() => {}); setup(); afterEach(() => {}); beforeEach(() => {});",
		],
	},
};
