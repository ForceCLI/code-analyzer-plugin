#!/usr/bin/env node
// Extracts the RuleTester cases of the tests of
// @salesforce-ux/eslint-plugin-slds 1.2.1 (packages/eslint-plugin-slds/test/
// rules of salesforce-ux/slds-linter at tag 1.2.1) and records what the
// installed plugin's rules report for each case in ESLint 9.39.5, with the
// languages and language options of code analyzer's SLDS configuration
// elements: @eslint/css's "css/css" language with {tolerant: true}, and
// ESLint's JavaScript language with @html-eslint/parser, ecmaVersion 2021
// and sourceType "module".
//
// Usage:
//   node extract-slds-rule-cases.js <node_modules folder> <output folder> <test file or case file>...
//
// <node_modules folder> is code analyzer's node_modules folder. The tests
// require the plugin's TypeScript sources (src/rules/...); the script loads
// the installed plugin's build of the same module (build/rules/...)
// instead. A test runs its cases with RuleTester; the rule of the cases is
// the rule the test requires, except that the tests of the deprecated
// no-deprecated-slds-classes rule are recorded with no-deprecated-classes-
// slds2, whose CSS visitor is the same function. The tests of rules that
// code analyzer does not configure (no-hardcoded-values-slds1,
// no-deprecated-tokens-slds1) and of enforce-bem-usage's CSS visitor
// (enforce-bem-usage-v9.test.js; code analyzer configures enforce-bem-usage
// for HTML files only) are not recorded.
//
// A case file written for this port is a module that exports
// {rule, language, valid, invalid}, or a list of them. The cases of all
// the files of a run are written together, per rule.
//
// For each rule it writes <output folder>/<rule>.json: the code, options,
// filename and language of every case, and the messages ESLint's Linter
// gives with the rule turned on, or the first line of the error ESLint
// throws.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

const [nodeModules, outputFolder, ...testFiles] = process.argv.slice(2);
if (!nodeModules || !outputFolder || testFiles.length === 0) {
	console.error('usage: node extract-slds-rule-cases.js <node_modules folder> <output folder> <test file>...');
	process.exit(2);
}

const resolveInstalled = (request) => require.resolve(request, {paths: [nodeModules]});
const eslintDir = path.dirname(resolveInstalled('eslint/package.json'));
const {Linter} = require(path.join(eslintDir, 'lib/api.js'));
const css = require(resolveInstalled('@eslint/css'));
const cssPlugin = css.default || css;
const htmlParser = require(resolveInstalled('@html-eslint/parser'));
const pluginDir = path.join(nodeModules, '@salesforce-ux/eslint-plugin-slds');

let runs = [];
let requiredRule = null;
class FakeRuleTester {
	constructor(config) {
		this.config = config || {};
	}
	run(name, rule, tests) {
		runs.push({config: this.config, rule: requiredRule, valid: tests.valid || [], invalid: tests.invalid || []});
	}
}
FakeRuleTester.describe = (name, fn) => fn();
FakeRuleTester.it = (name, fn) => fn();
global.describe = (name, fn) => fn();
global.it = (name, fn) => fn();
global.test = (name, fn) => fn();
global.expect = () => new Proxy({}, {get: () => () => {}});

const realLoad = Module._load;
Module._load = function (request, parent, isMain) {
	if (request === 'eslint') {
		return {...realLoad.call(this, resolveInstalled('eslint'), parent, isMain), RuleTester: FakeRuleTester};
	}
	const src = request.match(/(?:^|\/)src\/(rules\/.*)$/);
	if (src) {
		const target = path.join(pluginDir, 'build', src[1] + '.js');
		requiredRule = path.basename(src[1]);
		return realLoad.call(this, target, parent, isMain);
	}
	if (!request.startsWith('.') && !request.startsWith('node:') && !path.isAbsolute(request)) {
		try {
			return realLoad.call(this, resolveInstalled(request), parent, isMain);
		} catch {
			return realLoad.call(this, request, parent, isMain);
		}
	}
	return realLoad.call(this, request, parent, isMain);
};

const plugin = require(pluginDir);

function describeFix(fix) {
	return fix ? {range: fix.range, text: fix.text} : null;
}

function languageOf(config, item) {
	const parser = item.languageOptions?.parser || config.languageOptions?.parser;
	if (parser) {
		return 'html';
	}
	return config.language === 'css/css' || item.language === 'css/css' ? 'css' : 'html';
}

function verify(ruleName, language, item) {
	const rule = plugin.rules[ruleName];
	const linter = new Linter({cwd: process.cwd()});
	const ruleConfig = ['error', ...(item.options || [])];
	const filename = item.filename || (language === 'css' ? 'test.css' : 'test.html');
	// ESLint lints only files that a pattern other than "**/*" matches.
	const base = {
		files: ['**/' + path.basename(filename)],
		plugins: {'@salesforce-ux/slds': {rules: {[ruleName]: rule}}},
		rules: {['@salesforce-ux/slds/' + ruleName]: ruleConfig},
		linterOptions: {reportUnusedDisableDirectives: 'off'},
	};
	const config = language === 'css'
		? {...base, language: 'css/css', plugins: {...base.plugins, css: cssPlugin}, languageOptions: {tolerant: true}}
		: {...base, languageOptions: {parser: htmlParser, ecmaVersion: 2021, sourceType: 'module'}};
	return linter.verify(item.code, config, filename);
}

const outputs = new Map();
function record(ruleName, language, items, valid) {
	if (!plugin.rules[ruleName]) {
		throw new Error(`the plugin has no rule ${ruleName}`);
	}
	if (!outputs.has(ruleName)) {
		outputs.set(ruleName, []);
	}
	for (const c of items) {
		const item = typeof c === 'string' ? {code: c} : c;
		let messages = [];
		let error;
		try {
			messages = verify(ruleName, language, item);
		} catch (e) {
			error = e.message.split('\n')[0];
		}
		outputs.get(ruleName).push({
			valid,
			name: item.name,
			code: item.code,
			options: item.options || [],
			parser: language,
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
}

const ruleOfTest = {
	'no-deprecated-slds-classes': 'no-deprecated-classes-slds2',
};
const notRecorded = new Set(['no-hardcoded-values-slds1', 'no-deprecated-tokens-slds1', 'enforce-bem-usage-v9']);

for (const testFile of testFiles) {
	const base = path.basename(testFile).replace(/(\.test)?\.js$/, '');
	if (notRecorded.has(base)) {
		continue;
	}
	runs = [];
	requiredRule = null;
	const exported = require(path.resolve(testFile));
	if (runs.length === 0) {
		for (const set of Array.isArray(exported) ? exported : [exported]) {
			if (set.rule) {
				runs.push({config: {language: set.language === 'css' ? 'css/css' : undefined, languageOptions: set.language === 'html' ? {parser: htmlParser} : undefined}, rule: set.rule, valid: set.valid || [], invalid: set.invalid || []});
			}
		}
	}
	for (const run of runs) {
		const ruleName = ruleOfTest[run.rule] || run.rule;
		const language = ruleOfTest[run.rule] ? 'css' : null;
		for (const [items, valid] of [[run.valid, true], [run.invalid, false]]) {
			for (const c of items) {
				const item = typeof c === 'string' ? {code: c} : c;
				const lang = language || languageOf(run.config, item);
				if (ruleOfTest[run.rule] && !item.filename) {
					item.filename = 'test.css';
				}
				record(ruleName, lang, [item], valid);
			}
		}
	}
}

fs.mkdirSync(outputFolder, {recursive: true});
for (const [ruleName, cases] of outputs) {
	const file = path.join(outputFolder, ruleName + '.json');
	fs.writeFileSync(file, JSON.stringify({rule: '@salesforce-ux/slds/' + ruleName, skipped: 0, cases}, null, 1) + '\n');
	console.log(`${ruleName}: ${cases.length} cases`);
}
