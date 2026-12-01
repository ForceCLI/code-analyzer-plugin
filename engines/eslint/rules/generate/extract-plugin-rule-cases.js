#!/usr/bin/env node
// Extracts the RuleTester cases of an ESLint plugin's rule tests and
// records what the plugin's installed rules report for each case in
// ESLint 9.39.5, with the parser and parser options that code analyzer's
// LWC configuration gives JavaScript files (@babel/eslint-parser with
// decorators and JSX), as the expected values of the Go rules' table tests.
//
// Usage:
//   node extract-plugin-rule-cases.js <node_modules folder> <plugin package> <rule prefix> <output folder> <test file>...
//
// <node_modules folder> is code analyzer's node_modules folder, which holds
// ESLint, @babel/eslint-parser and the plugins. <plugin package> is the
// plugin's package name (for example @lwc/eslint-plugin-lwc) and <rule
// prefix> the prefix of its rules in code analyzer (for example @lwc/lwc).
// Each test file calls RuleTester.run; the rule's name is the file's base
// name without ".js". A test file can also be a case file written for this
// port: a module that exports {valid, invalid} or a map from rule names to
// {valid, invalid}.
//
// For each rule it writes <output folder>/<rule>.json: the code, options,
// filename and settings of every valid and invalid case, and the messages
// that ESLint's Linter gives with the rule turned on, or the first line of
// the error ESLint throws when the rule throws. Runs of a RuleTester
// configured with another parser (TypeScript) are left out, since code
// analyzer parses JavaScript files of the LWC configuration with Babel.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

const [nodeModules, pluginPackage, rulePrefix, outputFolder, ...testFiles] = process.argv.slice(2);
if (!nodeModules || !pluginPackage || !rulePrefix || !outputFolder || testFiles.length === 0) {
	console.error('usage: node extract-plugin-rule-cases.js <node_modules folder> <plugin package> <rule prefix> <output folder> <test file>...');
	process.exit(2);
}

const resolveInstalled = (request) => require.resolve(request, {paths: [nodeModules]});
const eslintDir = path.dirname(resolveInstalled('eslint/package.json'));
const {Linter} = require(path.join(eslintDir, 'lib/api.js'));
const babelParser = require(resolveInstalled('@babel/eslint-parser'));
const plugin = require(resolveInstalled(pluginPackage));

// The language options code analyzer's LWC configuration gives a .js file
// (engines/eslint/language_options.json).
const languageOptionsFile = path.join(__dirname, '../../language_options.json');
const jsOptions = JSON.parse(fs.readFileSync(languageOptionsFile, 'utf8'))['.js'];
// The engine adds @babel/preset-react to the Babel options
// (base-config.ts), which language_options.json leaves out.
const engineDir = path.dirname(resolveInstalled('@salesforce/code-analyzer-eslint-engine/package.json'));
const parserOptions = {
	...jsOptions.parserOptions,
	sourceType: undefined,
	babelOptions: {
		...jsOptions.parserOptions.babelOptions,
		configFile: false,
		presets: [require.resolve('@babel/preset-react', {paths: [engineDir]})],
	},
};

let runs = [];
class FakeRuleTester {
	constructor(config) {
		this.config = config || {};
	}
	run(name, rule, tests) {
		runs.push({config: this.config, valid: tests.valid || [], invalid: tests.invalid || []});
	}
	static only(item) {
		return item;
	}
}
FakeRuleTester.setDefaultConfig = () => {};
FakeRuleTester.describe = (name, fn) => fn();
FakeRuleTester.it = (name, fn) => fn();
// Test files run by mocha can call describe and it as globals
// (@lwc/eslint-plugin-lwc's no-dupe-class-members test does).
globalThis.describe ??= FakeRuleTester.describe;
globalThis.it ??= FakeRuleTester.it;

const realLoad = Module._load;
Module._load = function (request, parent, isMain) {
	if (request === 'eslint') {
		return {...realLoad.call(this, resolveInstalled('eslint'), parent, isMain), RuleTester: FakeRuleTester};
	}
	if (!request.startsWith('.') && !request.startsWith('node:') && !path.isAbsolute(request)) {
		try {
			return realLoad.call(this, request, parent, isMain);
		} catch {
			return realLoad.call(this, resolveInstalled(request), parent, isMain);
		}
	}
	return realLoad.call(this, request, parent, isMain);
};

function describeFix(fix) {
	return fix ? {range: fix.range, text: fix.text} : null;
}

function usesOtherParser(config) {
	const languageOptions = config.languageOptions || {};
	if (languageOptions.parser && languageOptions.parser !== babelParser && !String(languageOptions.parser.meta?.name).includes('babel')) {
		return true;
	}
	const plugins = languageOptions.parserOptions?.babelOptions?.parserOpts?.plugins || [];
	return plugins.some(p => p === 'typescript' || (Array.isArray(p) && p[0] === 'typescript'));
}

function recordRule(ruleName, selectedRuns) {
	const rule = plugin.rules[ruleName];
	if (!rule) {
		throw new Error(`${pluginPackage} has no rule ${ruleName}`);
	}
	const cases = [];
	let skipped = 0;
	for (const run of selectedRuns) {
		if (usesOtherParser(run.config)) {
			skipped += run.valid.length + run.invalid.length;
			continue;
		}
		const all = [...run.valid.map(c => ({c, valid: true})), ...run.invalid.map(c => ({c, valid: false}))];
		for (const {c, valid} of all) {
			const item = typeof c === 'string' ? {code: c} : c;
			if (item.languageOptions?.parser || usesOtherParser({languageOptions: item.languageOptions || {}})) {
				skipped++;
				continue;
			}
			const linter = new Linter({cwd: process.cwd()});
			const ruleConfig = ['error', ...(item.options || [])];
			const filename = item.filename || 'test.js';
			let messages = [];
			let error;
			try {
				// ESLint does not match a file by '**/*' alone, so files
				// with other extensions than .js, .mjs and .cjs (the .ts
				// files of some cases) need '**/*.*'.
				messages = linter.verify(item.code, {
					files: ['**/*', '**/*.*'],
					plugins: {test: {rules: {[ruleName]: rule}}},
					rules: {['test/' + ruleName]: ruleConfig},
					languageOptions: {
						ecmaVersion: jsOptions.ecmaVersion,
						sourceType: 'module',
						parser: babelParser,
						parserOptions,
						globals: item.languageOptions?.globals || {},
					},
					settings: item.settings || {},
					linterOptions: {reportUnusedDisableDirectives: 'off'},
				}, filename);
			} catch (e) {
				// The first line of the error: its message without the file
				// and rule that ESLint appends.
				error = e.message.split('\n')[0];
			}
			cases.push({
				valid,
				name: item.name,
				code: item.code,
				options: item.options || [],
				parser: 'babel',
				filename: item.filename,
				settings: item.settings,
				globals: Object.entries(item.languageOptions?.globals || {}).map(([name, value]) => ({name, value: String(value)})),
				error,
				messages: messages.map(m => ({
					ruleId: m.ruleId ? m.ruleId.replace(/^test\//, rulePrefix + '/') : null,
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
	const file = path.join(outputFolder, ruleName + '.json');
	fs.writeFileSync(file, JSON.stringify({rule: rulePrefix + '/' + ruleName, skipped, cases}, null, 1) + '\n');
	console.log(`${ruleName}: ${cases.length} cases, ${skipped} with other parsers left out`);
}

fs.mkdirSync(outputFolder, {recursive: true});
for (const testFile of testFiles) {
	runs = [];
	const exported = require(path.resolve(testFile));
	if (runs.length > 0) {
		recordRule(path.basename(testFile, '.js'), runs);
		continue;
	}
	if (Array.isArray(exported.valid) || Array.isArray(exported.invalid)) {
		recordRule(path.basename(testFile, '.js'), [{config: {}, valid: exported.valid || [], invalid: exported.invalid || []}]);
		continue;
	}
	for (const [ruleName, tests] of Object.entries(exported)) {
		recordRule(ruleName, [{config: {}, valid: tests.valid || [], invalid: tests.invalid || []}]);
	}
}
