// Cases written for the Go port of the eslint-plugin-import rules
// no-unused-modules, prefer-default-export, no-import-module-exports,
// group-exports, exports-last and unambiguous, for branches the plugin's
// tests do not cover with code analyzer's Babel options: the listing of
// no-unused-modules' src (folders, globs, ignoreExports, a JSON .eslintrc
// with ignorePatterns, package entries), its usage through export *,
// namespace and dynamic imports, and the rules that check
// parserOptions.sourceType, whose cases with "espree: true" run with espree
// and sourceType "module". They use the fixtures of
// tests/files/port-cases/g3, which are written for these cases and are not
// files of eslint-plugin-import. generate/extract-import-rule-cases.js
// records what the installed plugin reports for them in testdata/extra;
// each export of this module is the cases of one rule.
'use strict';

const fs = require('node:fs');
const path = require('node:path');

// The script runs with the testdata folder as the working directory.
const g3 = (...parts) => path.join(process.cwd(), 'tests/files/port-cases/g3', ...parts);
const fixture = (file) => fs.readFileSync(g3(file), 'utf8');
const unusedOptions = [{unusedExports: true, src: [g3('unused')]}];
const unusedCase = (file, extra) => ({code: fixture(file), filename: 'port-cases/g3/' + file, options: unusedOptions, ...extra});

module.exports = {
	'no-unused-modules': {
		valid: [
			unusedCase('unused/d.js'),
			unusedCase('unused/f.js'),
			unusedCase('unused/h.js'),
			unusedCase('unused/pkg/main.js'),
			unusedCase('unused/skip/skipped.js'),
			unusedCase('unused/ignored-x.js', {options: [{unusedExports: true, src: [g3('unused')], ignoreExports: [g3('unused/ignored-*.js')]}]}),
			unusedCase('unused/c.js', {options: [{unusedExports: true, src: [g3('unused', '**', '*.js')]}]}),
			{code: 'export const a = 1;', filename: 'port-cases/g3/outside.js', options: unusedOptions},
			{code: 'export const a = 1;', filename: 'port-cases/g3/unused/none.js', options: [{missingExports: true}]},
			{code: 'export * from "./d";', filename: 'port-cases/g3/unused/none.js', options: [{missingExports: true}]},
		],
		invalid: [
			unusedCase('unused/a.js'),
			unusedCase('unused/b.js'),
			unusedCase('unused/skip/kept.js'),
			unusedCase('unused/pkg/other.js'),
			unusedCase('unused/arr.js'),
			unusedCase('unused/a.js', {options: [{unusedExports: true, src: [g3('unused', 'a.js')]}]}),
			unusedCase('unused/e.js', {options: [{unusedExports: true, missingExports: true, src: [g3('unused')]}]}),
			{code: 'const a = 1;', filename: 'port-cases/g3/unused/none.js', options: [{missingExports: true}]},
			{code: '// nothing', filename: 'port-cases/g3/unused/none.js', options: [{missingExports: true}]},
			{code: 'export const a = 1;', filename: 'port-cases/g3/unused/a.js', options: [{unusedExports: true, src: [g3('no-such-folder')]}]},
			{code: 'export const a = 1;', filename: 'port-cases/g3/unused/a.js', options: [{unusedExports: true, src: [g3('unused', '*.jsx')]}]},
		],
	},
	'prefer-default-export': {
		valid: [
			'export const { a, b: [c] } = obj;',
			'const a = 1; export { a as default };',
			'export * from "./x"; export const a = 1;',
			{code: 'export const a = 1;', options: [{target: 'any'}], espree: true},
		],
		invalid: [
			'export const { ...rest } = obj;',
			'export const [, b] = arr;',
			'const a = 1; export { a };',
			{code: 'export const a = 1; export function b() {}', options: [{target: 'any'}]},
			{code: 'export class A {}', options: [{target: 'single'}]},
		],
	},
	'no-import-module-exports': {
		valid: [
			{code: fixture('entry/index.js'), filename: 'port-cases/g3/entry/index.js'},
			{code: 'import a from "a"; module.exports = a;', filename: 'port-cases/g3/entry/other.js', options: [{exceptions: ['**/entry/*.js']}]},
			'import exports from "x"; exports.a = 1;',
			'import a from "a"; function f(module) { module.exports = a; }',
			'import a from "a"; this.exports = a;',
		],
		invalid: [
			{code: fixture('entry/other.js'), filename: 'port-cases/g3/entry/other.js'},
			{code: 'import a from "a"; import b from "b"; exports.c = a;', filename: 'port-cases/g3/entry/other.js', options: [{exceptions: ['**/nothing/*.js']}]},
			{code: 'import a from "a"; export const b = 1; module.exports.c = a; exports.d = 1;', espree: true},
		],
	},
	'group-exports': {
		valid: [
			'export const a = 1;',
			'export { a } from "./x"; export { b } from "./y";',
			'module.exports.a.b = 1; module.exports = {};',
			'this.exports = 1; foo.bar = 2; exports.a.b = 1; exports.c = 2;',
			'module["exports"] = 1; module.exports = 2;',
			{code: 'export const a = 1; export * from "./x";', espree: true},
		],
		invalid: [
			'export const a = 1; export const b = 2;',
			'export { a } from "./x"; export { b } from "./x"; export const c = 1;',
			'export { a } from "1"; export { b } from "0"; export { c } from "1"; export { d } from "0";',
			'module.exports = {}; module.exports.a = 1;',
			'exports.a = 1; exports.b = 2;',
			'module.exports = {}; exports.a = 1; module.exports.b.c = 1;',
			{code: 'export const a = 1; export function b() {}', espree: true},
		],
	},
	'exports-last': {
		valid: [
			'const b = 2; export * from "x";',
			'export default 1;',
			'',
		],
		invalid: [
			'export const a = 1; const b = 2;',
			'export * from "x"; export default 1; foo(); export const c = 1; bar();',
		],
	},
	unambiguous: {
		valid: [
			'function x() {}',
			{code: 'import x from "y";', espree: true},
			{code: 'export {};', espree: true},
		],
		invalid: [
			{code: 'function x() {}', espree: true},
			{code: '', espree: true},
			{code: 'const a = import("x");', espree: true},
		],
	},
};
