// Cases written for the Go port of the mock rules of eslint-plugin-jest
// (no-restricted-jest-methods, no-confusing-set-timeout,
// prefer-mock-promise-shorthand, prefer-mock-return-shorthand,
// prefer-spy-on, prefer-importing-jest-globals and
// valid-mock-module-path), for branches the plugin's tests do not cover:
// names of Object.prototype's properties as restricted methods, calls in
// functions and blocks, spread and extra arguments, mutable bindings in
// returned values, and the module names that require.resolve finds from
// the installed plugin's folder (built-in modules, the exports and main
// of installed packages, specifiers it rejects). Recorded by
// generate/extract-jest-rule-cases.js in testdata/extra; each export of
// this module is the cases of one rule.
'use strict';

module.exports = {
	'no-restricted-jest-methods': {
		valid: [
			{code: 'jest.fn(); jest.mock("a");', options: [{spyOn: null}]},
		],
		invalid: [
			{code: 'jest.toString(); jest.constructor(); jest.hasOwnProperty("a"); jest["valueOf"]();', options: [{}]},
			{code: 'jest.fn().mockReturnValue(1); jest.advanceTimersByTime(1);', options: [{fn: '', advanceTimersByTime: 'Use real timers'}]},
		],
	},
	'no-confusing-set-timeout': {
		valid: [],
		invalid: [
			'{ jest.setTimeout(1); } if (a) { jest.setTimeout(2); } class A { static { jest.setTimeout(3); } }',
			'jest.useFakeTimers(); jest.setTimeout(1); jest["setTimeout"](2);',
		],
	},
	'prefer-mock-promise-shorthand': {
		valid: [
			'jest.fn().mockImplementation(async () => 1); jest.fn().mockReturnValue(Promise.all([]));',
		],
		invalid: [
			'jest.fn().mockReturnValue(Promise.resolve(...args)); jest.fn().mockReturnValueOnce(Promise.reject(1, 2));',
			'jest.fn().mockImplementation(function () { return Promise["resolve"](x); }); jest.fn()["mockImplementationOnce"](() => Promise.reject());',
		],
	},
	'prefer-mock-return-shorthand': {
		valid: [
			'let a = 1; jest.fn().mockImplementation(() => ({ [a]: 1 }));',
			'let a = 1; jest.fn().mockImplementation(() => f()[a]);',
			'var a = 1; jest.fn().mockImplementation(() => new A(...[a]));',
			'jest.fn().mockImplementation(() => { return; });',
		],
		invalid: [
			'let a = 1; jest.fn().mockImplementation(() => a.b);',
			'const a = 1; jest.fn().mockImplementation(() => typeof a ? `${a}` : -a);',
			'function f() { let b = 1; return jest.fn().mockImplementationOnce(function () { return { c: 1, ...d }; }); }',
		],
	},
	'prefer-spy-on': {
		valid: [
			'a = jest.fn(); a.b = jest.spyOn(c, "d"); a.b = jest?.fn();',
		],
		invalid: [
			'a["b"] = jest.fn(() => 1); a[b] = jest.fn().mockReturnValue(1).mockName("x"); a.b.c = jest.fn(...args).mockImplementation(() => 2);',
		],
	},
	'prefer-importing-jest-globals': {
		valid: [
			{code: 'expect(1).toBe(1);', options: [{types: []}]},
		],
		invalid: [
			"const x = 1, { test: t } = require('@jest/globals');\ntest('a', () => {});",
			"const { 'describe': d, it = 1, ...rest } = require('@jest/globals');\ndescribe('a', () => {});",
			"import { b, a } from '@jest/globals';\nimport c from 'c';\ndescribe('a', () => { it('b', () => {}); beforeEach(() => {}); });",
			{code: "it('a', () => { expect(1).toBe(1); });", options: [{types: ['expect']}]},
		],
	},
	'valid-mock-module-path': {
		valid: [
			'jest.mock("node:fs")',
			'jest.mock("fs/promises")',
			'jest.mock("node:test")',
			'jest.mock("eslint/package.json")',
			'jest.mock("eslint/use-at-your-own-risk")',
			'jest.mock("esutils")',
			'jest.mock("esutils/lib/code")',
			'jest.mock("esutils/lib/code.js")',
			'jest.mock("semver/functions/parse")',
			'jest.mock("semver/")',
			'jest.mock(`eslint/nope`)',
			'jest.mock("esutils/nope", () => {}, { virtual: true })',
			'jest.mock("esutils/nope", () => {}, { virtual: /a/ })',
			'jest.mock("esutils/nope", () => {}, { virtual: 1n })',
			'jest.mock("esutils/nope", () => {}, { virtual: null, virtual: true })',
		],
		invalid: [
			'jest.mock("test")',
			'jest.mock("node:nope")',
			'jest.mock("eslint/lib/api.js")',
			'jest.mock("eslint/nope")',
			'jest.mock("eslint/")',
			'jest.mock("esutils/nope")',
			'jest.mock("/nonexistent/module/path")',
			'jest.mock("#foo")',
			'jest.mock("")',
			'jest.mock("esutils/nope", () => {}, { virtual: 0n })',
		],
	},
};
