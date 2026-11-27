// Cases written for the Go port of the eslint-plugin-jest rules, for
// branches the plugin's tests do not cover: matcher names that are
// properties of Object.prototype (as string literals: for identifiers the
// fix's text is a function, which ESLint does not serialize), imports of @jest/globals through
// require and dynamic import, the globalPackage setting and local
// bindings of jest's names. generate/extract-jest-rule-cases.js records
// what the installed plugin reports for them in testdata/extra; each
// export of this module is the cases of one rule.
'use strict';

module.exports = {
	'valid-expect-in-promise': {
		valid: [],
		invalid: [
			"it('x', () => p = promise.then(() => { expect(1).toBe(1); }));",
			"it('x', () => { p = promise.then(() => { expect(1).toBe(1); }); });",
		],
	},
	'no-alias-methods': {
		valid: ["expect(a).toBe(1); expect(a)['toHaveBeenCalled']();"],
		invalid: [
			"expect(a)['valueOf'](); expect(a)['__proto__']();",
			"expect(a).not.toBeCalled(); expect(a).resolves['toThrowError']();",
		],
	},
	'no-focused-tests': {
		valid: ["const { fit } = require('other'); fit('a', () => {});"],
		invalid: [
			"const { fit: f, describe } = require('@jest/globals'); f('a', () => {}); describe.only('b', () => {});",
			"async function g() { const { fdescribe } = await import('@jest/globals'); fdescribe('a', () => {}); }",
			{code: "import { fit as focus } from 'vitest'; focus('a', () => {});", settings: {jest: {globalPackage: 'vitest'}}},
			{code: "import { it } from 'vitest'; it.only('a', () => {});", settings: {jest: {globalPackage: 'vitest'}}},
		],
	},
	'no-disabled-tests': {
		valid: ["function pending() {} pending();", "import { xit } from 'other'; xit('a', () => {});"],
		invalid: ["pending(); xtest('a', () => {}); test.skip('b'); describe['skip']('c', () => {});"],
	},
	'valid-expect': {
		valid: [],
		invalid: [
			"test('a', () => { expect(a).resolves.toBe(1); expect().toBe(1); expect(a, b).toBe(1); expect(a).not; expect(a).foo.bar.toBe(1); });",
			{code: "test('a', async () => { expect(a).resolves.toBe(1); return expect(b).rejects.toBe(2); });", options: [{alwaysAwait: true, minArgs: 2, maxArgs: 3}]},
			"test('a', () => { Promise.all([expect(a).resolves.toBe(1), expect(b).resolves.toBe(2)]); });",
			{code: "test('a', () => { expect(a, b, c).toBe(1); expect(a, b).toBe(1); });", options: [{maxArgs: 1.5}]},
		],
	},
	'valid-title': {
		valid: [{code: "describe('ok', () => {}); test(`x`, () => {});", options: [{mustMatch: {describe: '^ok'}, mustNotMatch: '^bad'}]}],
		invalid: [
			"describe('', () => {}); test(' a ', () => {}); it('it works', () => {}); test.each([])('%x', () => {}); describe(1, () => {});",
			{code: "test('bad title', () => {}); describe('other', () => {});", options: [{mustNotMatch: ['^bad', 'no bad'], mustMatch: {describe: ['^ok', 'start with ok']}, disallowedWords: ['TITLE']}]},
		],
	},
	'no-jasmine-globals': {
		valid: ["const spyOn = 1; spyOn(a);"],
		invalid: ["jasmine.DEFAULT_TIMEOUT_INTERVAL = 1e21; jasmine.DEFAULT_TIMEOUT_INTERVAL = 'x'; jasmine.DEFAULT_TIMEOUT_INTERVAL = /a/g; jasmine.other = 1; jasmine.any(Object); jasmine.foo();"],
	},
	'expect-expect': {
		valid: [{code: "it('a', () => { assert.ok(1); });", options: [{assertFunctionNames: ['assert.*']}]}],
		invalid: [
			{code: "it('a', () => { assertSomething(); }); test.todo('b'); myTest('c', () => {});", options: [{assertFunctionNames: ['assert(?!S)*'], additionalTestBlockFunctions: ['myTest']}]},
		],
	},
};
