#!/usr/bin/env node
// Extracts the RuleTester cases of ESLint's rule tests (tests/lib/rules at
// tag v9.39.5) and records what ESLint 9.39.5 reports for each case, as
// the expected values of the Go rules' table tests.
//
// Usage:
//   node extract-rule-cases.js <eslint source checkout> <node_modules folder> <output folder> <rule>...
//
// For each rule it writes <output folder>/<rule>.json: the code, options,
// language options and settings of every valid and invalid case, and the
// messages that ESLint's Linter gives with the rule turned on (rule,
// message, location, fix and suggestions). Cases that use a parser other
// than espree are left out, since the Go rules are tested with skyfire's
// espree-compatible trees.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

const [eslintSource, nodeModules, outputFolder, ...ruleNames] = process.argv.slice(2);
if (!eslintSource || !nodeModules || !outputFolder || ruleNames.length === 0) {
	console.error('usage: node extract-rule-cases.js <eslint source checkout> <node_modules folder> <output folder> <rule>...');
	process.exit(2);
}

const eslintDir = path.dirname(require.resolve('eslint/package.json', {paths: [nodeModules]}));
const {Linter} = require(path.join(eslintDir, 'lib/api.js'));
const {builtinRules} = require(path.join(eslintDir, 'lib/unsupported-api.js'));

let captured = [];
class FakeRuleTester {
	constructor(config) {
		this.config = config || {};
	}
	run(name, rule, tests) {
		// A test file can run several testers, such as one with espree and
		// one with the TypeScript parser.
		captured.push({config: this.config, valid: tests.valid || [], invalid: tests.invalid || []});
	}
	static only(item) {
		return item;
	}
}
FakeRuleTester.setDefaultConfig = () => {};

const realLoad = Module._load;
Module._load = function (request, parent, isMain) {
	if (request.endsWith('/lib/rule-tester/rule-tester') || request.endsWith('/lib/rule-tester')) {
		return FakeRuleTester;
	}
	// tests/_utils requires fs-teardown, a development dependency of ESLint
	// that is not installed; the rule tests use only its unIndent helper,
	// which does not need it.
	if (request === 'fs-teardown') {
		return {createTeardown() {}, addFile() {}};
	}
	// The library modules the tests require are taken from the installed
	// ESLint 9.39.5, whose dependencies are installed.
	if (request.startsWith('.') && parent && parent.filename) {
		const resolved = path.resolve(path.dirname(parent.filename), request);
		const sourceLib = path.join(eslintSource, 'lib') + path.sep;
		if (resolved.startsWith(sourceLib)) {
			return realLoad.call(this, path.join(eslintDir, 'lib', resolved.slice(sourceLib.length)), parent, isMain);
		}
	}
	if (!request.startsWith('.') && !request.startsWith('node:') && !path.isAbsolute(request)) {
		try {
			return realLoad.call(this, request, parent, isMain);
		} catch {
			return realLoad.call(this, require.resolve(request, {paths: [nodeModules]}), parent, isMain);
		}
	}
	return realLoad.call(this, request, parent, isMain);
};

function merge(a, b) {
	const result = {...a};
	for (const [k, v] of Object.entries(b || {})) {
		if (v && typeof v === 'object' && !Array.isArray(v) && result[k] && typeof result[k] === 'object') {
			result[k] = merge(result[k], v);
		} else {
			result[k] = v;
		}
	}
	return result;
}

function describeFix(fix) {
	return fix ? {range: fix.range, text: fix.text} : null;
}

fs.mkdirSync(outputFolder, {recursive: true});
for (const ruleName of ruleNames) {
	captured = [];
	require(path.join(eslintSource, 'tests/lib/rules', ruleName + '.js'));
	const rule = builtinRules.get(ruleName);
	const cases = [];
	let skipped = 0;
	const all = captured.flatMap(run => [
		...run.valid.map(c => ({c, valid: true, run})),
		...run.invalid.map(c => ({c, valid: false, run})),
	]);
	for (const {c, valid, run} of all) {
		const item = typeof c === 'string' ? {code: c} : c;
		const config = merge(run.config, {languageOptions: item.languageOptions || {}, settings: item.settings || {}});
		const languageOptions = config.languageOptions || {};
		if (languageOptions.parser) {
			skipped++;
			continue;
		}
		const linter = new Linter();
		const ruleConfig = ['error', ...(item.options || [])];
		const messages = linter.verify(item.code, {
			plugins: {test: {rules: {[ruleName]: rule}}},
			rules: {['test/' + ruleName]: ruleConfig},
			languageOptions,
			settings: config.settings,
		}, item.filename || 'test.js');
		cases.push({
			valid,
			name: item.name,
			code: item.code,
			options: item.options || [],
			ecmaVersion: languageOptions.ecmaVersion ?? 'latest',
			sourceType: languageOptions.sourceType ?? 'module',
			jsx: Boolean(languageOptions.parserOptions?.ecmaFeatures?.jsx),
			globalReturn: Boolean(languageOptions.parserOptions?.ecmaFeatures?.globalReturn),
			impliedStrict: Boolean(languageOptions.parserOptions?.ecmaFeatures?.impliedStrict),
			globals: Object.entries(languageOptions.globals || {}).map(([name, value]) => ({name, value: String(value)})),
			messages: messages.map(m => ({
				ruleId: m.ruleId === 'test/' + ruleName ? ruleName : (m.ruleId ?? null),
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
	const file = path.join(outputFolder, ruleName + '.json');
	fs.writeFileSync(file, JSON.stringify({rule: ruleName, skipped, cases}, null, 1) + '\n');
	console.log(`${ruleName}: ${cases.length} cases, ${skipped} with other parsers left out`);
}
