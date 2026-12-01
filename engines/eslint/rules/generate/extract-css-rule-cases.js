#!/usr/bin/env node
// Extracts the RuleTester cases of the tests of @eslint/css 0.9.0
// (tests/rules of eslint/css at tag css-v0.9.0) and records what the
// installed plugin's rules report for each case in ESLint 9.39.5, with the
// language and language options code analyzer gives CSS files: @eslint/
// css's "css/css" language with {tolerant: true}.
//
// Usage:
//   node extract-css-rule-cases.js <node_modules folder> <dedent package folder> <output folder> <test file or case file>...
//
// <node_modules folder> is code analyzer's node_modules folder. The tests
// are ES modules that import the rule from the plugin's sources, the
// plugin, the tailwind syntax of the plugin's sources, RuleTester and the
// dedent package, which code analyzer does not install; <dedent package
// folder> is an unpacked copy of it (dedent 1.6.0). The script drops the
// import declarations and runs the rest of a test with the installed
// plugin's rule of the same name in place of the source module.
//
// The tests run without tolerant parsing, so cases whose code does not
// parse are recorded with the messages code analyzer's tolerant parsing
// gives. Cases with the customSyntax language option are not recorded:
// code analyzer does not accept customSyntax in a configuration. They are
// counted in "skipped".
//
// A case file written for this port is a CommonJS module that exports
// {rule, valid, invalid}, or a list of them. The cases of all the files of
// a run are written together, per rule.
//
// For each rule it writes <output folder>/<rule>.json: the code, options
// and filename of every case, and the messages ESLint's Linter gives with
// the rule turned on, or the first line of the error ESLint throws.

'use strict';

const fs = require('node:fs');
const path = require('node:path');

const [nodeModules, dedentDir, outputFolder, ...testFiles] = process.argv.slice(2);
if (!nodeModules || !dedentDir || !outputFolder || testFiles.length === 0) {
	console.error('usage: node extract-css-rule-cases.js <node_modules folder> <dedent package folder> <output folder> <test file>...');
	process.exit(2);
}

const resolveInstalled = (request) => require.resolve(request, {paths: [nodeModules]});
const eslintDir = path.dirname(resolveInstalled('eslint/package.json'));
const {Linter} = require(path.join(eslintDir, 'lib/api.js'));
const cssModule = require(resolveInstalled('@eslint/css'));
const plugin = cssModule.default || cssModule;
const dedentModule = require(path.resolve(dedentDir));
const dedent = dedentModule.default || dedentModule;

let runs = [];
class FakeRuleTester {
	constructor(config) {
		this.config = config || {};
	}
	run(name, rule, tests) {
		runs.push({rule: name, valid: tests.valid || [], invalid: tests.invalid || []});
	}
}

function describeFix(fix) {
	return fix ? {range: fix.range, text: fix.text} : null;
}

function verify(ruleName, item) {
	const linter = new Linter({cwd: process.cwd()});
	const filename = item.filename || 'test.css';
	const config = {
		// ESLint lints only files that a pattern other than "**/*" matches.
		files: ['**/' + path.basename(filename)],
		plugins: {css: plugin},
		language: 'css/css',
		languageOptions: {tolerant: true},
		rules: {['css/' + ruleName]: ['error', ...(item.options || [])]},
		linterOptions: {reportUnusedDisableDirectives: 'off'},
	};
	return linter.verify(item.code, config, filename);
}

const outputs = new Map();
function record(ruleName, item, valid) {
	if (!outputs.has(ruleName)) {
		outputs.set(ruleName, {skipped: 0, cases: []});
	}
	const out = outputs.get(ruleName);
	if (item.languageOptions && 'customSyntax' in item.languageOptions) {
		out.skipped++;
		return;
	}
	let messages = [];
	let error;
	try {
		messages = verify(ruleName, item);
	} catch (e) {
		error = e.message.split('\n')[0];
	}
	out.cases.push({
		valid,
		name: item.name,
		code: item.code,
		options: item.options || [],
		parser: 'css',
		filename: item.filename,
		error,
		messages: messages.map(m => ({
			ruleId: m.ruleId,
			fatal: Boolean(m.fatal),
			message: m.message,
			line: m.line,
			column: m.column,
			endLine: m.endLine ?? null,
			endColumn: m.endColumn ?? null,
			fix: describeFix(m.fix),
			suggestions: (m.suggestions || []).map(s => ({desc: s.desc, fix: describeFix(s.fix)})),
		})),
	});
}

function loadTest(file) {
	const source = fs.readFileSync(file, 'utf8');
	if (!/^import /m.test(source)) {
		const exported = require(path.resolve(file));
		for (const set of Array.isArray(exported) ? exported : [exported]) {
			runs.push({rule: set.rule, valid: set.valid || [], invalid: set.invalid || []});
		}
		return;
	}
	const ruleName = path.basename(file).replace(/\.test\.js$/, '');
	const rule = plugin.rules[ruleName];
	if (!rule) {
		throw new Error(`the plugin has no rule ${ruleName}`);
	}
	const body = source.replace(/^import [^;]*;$/gm, '');
	// The tailwind syntax is used only with customSyntax, whose cases are not recorded.
	new Function('RuleTester', 'rule', 'css', 'dedent', 'tailwindSyntax', body)(FakeRuleTester, rule, plugin, dedent, {});
}

for (const testFile of testFiles) {
	runs = [];
	loadTest(testFile);
	for (const run of runs) {
		if (!plugin.rules[run.rule]) {
			throw new Error(`the plugin has no rule ${run.rule}`);
		}
		for (const [items, valid] of [[run.valid, true], [run.invalid, false]]) {
			for (const c of items) {
				record(run.rule, typeof c === 'string' ? {code: c} : c, valid);
			}
		}
	}
}

fs.mkdirSync(outputFolder, {recursive: true});
for (const [ruleName, {skipped, cases}] of outputs) {
	const file = path.join(outputFolder, ruleName + '.json');
	fs.writeFileSync(file, JSON.stringify({rule: 'css/' + ruleName, skipped, cases}, null, 1) + '\n');
	console.log(`${ruleName}: ${cases.length} cases, ${skipped} skipped`);
}
