#!/usr/bin/env node
// Extracts the RuleTester cases of typescript-eslint's rule tests
// (packages/eslint-plugin/tests/rules at tag v8.74.0, TypeScript sources
// transpiled with the installed typescript package) and records what the
// installed @typescript-eslint/eslint-plugin 8.74.0 reports for each case
// in ESLint 9.39.5 with @typescript-eslint/parser and the parser options
// of code analyzer's TypeScript configuration, as the expected values of
// the Go rules' tests.
//
// Usage:
//   node extract-tseslint-rule-cases.js <node_modules folder> <typescript-eslint checkout> <output folder> <rule>...
//
// The tests of a rule are tests/rules/<rule>.test.ts or the files of the
// folder tests/rules/<rule> and its subfolders. Each case is parsed with the parser options
// of code analyzer's .ts configuration (engines/eslint/language_options.json)
// without projectService, overridden by those of the RuleTester and the
// case, as @typescript-eslint/rule-tester merges them. The file name is
// the case's or rule-tester's default (file.ts, or react.tsx when the
// test's parser options enable JSX). Cases that set `project` or
// projectService are linted with that project (projectService: the
// tsconfig.json nearest the file, in the copy of the fixtures folder), and
// their tsconfig's emitDecoratorMetadata and experimentalDecorators are
// recorded as parser options. Left out, and counted as skipped: cases with
// another parser, cases marked skip, and runs of rules other than the
// plugin's rule (such as a rule defined by the test).
//
// For each rule it writes <output folder>/<rule>.json. An argument
// "<rule>:<file>" records instead the cases of the rule that <file>
// exports ({<rule>: {valid, invalid}}), cases written for this port, in
// <output folder>/extra/<rule>.json; those of a rule that requires type
// information are linted as createRuleTesterWithTypes's cases are.
//
// Rules that require type information are tested with
// createRuleTesterWithTypes, whose parser options set tsconfigRootDir to
// the fixtures folder and projectService unless the test names a
// `project`. Their cases are linted as files of the fixtures folder
// <output folder>/typed/fixtures (a copy of the checkout's
// tests/fixtures, which the Go tests use too), with projectService or the
// test's project, and recorded with the file name relative to that folder
// and the parser options projectService or project. The tests of
// consistent-type-exports, no-unsafe-member-access and no-unsafe-return
// use RuleTester with projectService (a `project` before typescript-eslint
// 8.74.0) in place of createRuleTesterWithTypes; their cases are recorded
// the same way. One no-floating-promises
// option names the fixture file by its path from the working directory, so
// the recording is made from engines/eslint/rules with the output folder
// tseslint/testdata.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

const [nodeModules, checkout, outputFolder, ...ruleNames] = process.argv.slice(2);
if (!nodeModules || !checkout || !outputFolder || ruleNames.length === 0) {
	console.error('usage: node extract-tseslint-rule-cases.js <node_modules folder> <typescript-eslint checkout> <output folder> <rule>...');
	process.exit(2);
}

const resolveInstalled = (request) => require.resolve(request, {paths: [nodeModules]});
const eslintDir = path.dirname(resolveInstalled('eslint/package.json'));
const {Linter} = require(path.join(eslintDir, 'lib/api.js'));
const tsParser = require(resolveInstalled('@typescript-eslint/parser'));
const plugin = require(resolveInstalled('@typescript-eslint/eslint-plugin'));
const pluginDir = path.dirname(resolveInstalled('@typescript-eslint/eslint-plugin/package.json'));
const ts = require(resolveInstalled('typescript'));

const tsOptions = JSON.parse(fs.readFileSync(path.join(__dirname, '../../language_options.json'), 'utf8'))['.ts'];
const baseParserOptions = {...tsOptions.parserOptions};
delete baseParserOptions.projectService;

const testsDir = path.join(path.resolve(checkout), 'packages', 'eslint-plugin', 'tests');
const fixturesDir = path.join(testsDir, 'fixtures');
const typedFixturesDir = path.join(path.resolve(outputFolder), 'typed', 'fixtures');
// currentFixturesDir is the fixtures folder of the rule whose tests are
// loaded: the copy for rules that require type information, the
// checkout's for the others.
let currentFixturesDir = fixturesDir;

let runs = [];
let otherRuns = 0;
class FakeRuleTester {
	constructor(config) {
		this.config = config || {};
	}
	run(name, rule, tests) {
		runs.push({rule, ruleName: name, config: this.config, valid: tests.valid || [], invalid: tests.invalid || []});
	}
	defineRule() {}
}
for (const name of ['afterAll', 'describe', 'describeSkip', 'it', 'itOnly', 'itSkip']) {
	FakeRuleTester[name] = () => {};
}

function noFormat(raw, ...keys) {
	return String.raw({raw}, ...keys);
}

function describe(name, fn) {
	fn();
}
describe.for = (items) => (name, fn) => items.forEach(item => fn(item));
describe.each = (items) => (name, fn) => items.forEach(item => (Array.isArray(item) ? fn(...item) : fn(item)));
describe.skip = () => {};
describe.only = describe;
// describe.skipIf skips the tests of the TypeScript 7 backend
// (TYPESCRIPT_ESLINT_EXPERIMENTAL_BACKEND=tsgo), which is not set here.
describe.skipIf = (condition) => (condition ? describe.skip : describe);
describe.runIf = (condition) => (condition ? describe : describe.skip);
const noop = () => {};
noop.each = () => noop;
noop.for = () => noop;
noop.skip = noop;
noop.only = noop;
noop.skipIf = () => noop;
noop.runIf = () => noop;
globalThis.describe = describe;
globalThis.it = noop;
globalThis.test = noop;
globalThis.expect = () => new Proxy({}, {get: () => noop});
globalThis.beforeAll = noop;
globalThis.afterAll = noop;
globalThis.beforeEach = noop;
globalThis.afterEach = noop;

Module._extensions['.ts'] = function (module, filename) {
	const source = fs.readFileSync(filename, 'utf8');
	const output = ts.transpileModule(source, {
		compilerOptions: {module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true},
		fileName: filename,
	});
	module._compile(output.outputText, filename);
};

const realLoad = Module._load;
Module._load = function (request, parent, isMain) {
	const fromTests = parent && parent.filename && parent.filename.startsWith(testsDir);
	if (request === '@typescript-eslint/rule-tester') {
		return {RuleTester: FakeRuleTester, noFormat};
	}
	if (request === 'vitest') {
		return {describe, it: noop, test: noop, expect: globalThis.expect, vi: {}};
	}
	if (fromTests && /(^|\/)RuleTester$/.test(request)) {
		return {
			// Upstream's createRuleTesterWithTypes sets tsconfigRootDir to the
			// fixtures folder, which a project is found in also for rules that
			// do not require type information (consistent-type-imports).
			createRuleTesterWithTypes: (parserOptions = {}) => new FakeRuleTester({languageOptions: {parserOptions: parserOptions.project ? {tsconfigRootDir: typedFixturesDir, ...parserOptions} : parserOptions}, withTypes: true}),
			getFixturesRootDir: () => currentFixturesDir,
		};
	}
	if (fromTests && /(^|\/)areOptionsValid$/.test(request)) {
		return {areOptionsValid: () => true};
	}
	const src = fromTests && request.match(/^(?:\.\.\/)+src\/(.*)$/);
	if (src) {
		return realLoad.call(this, path.join(pluginDir, 'dist', src[1]), parent, isMain);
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

function isObject(v) {
	return v !== null && typeof v === 'object' && !Array.isArray(v);
}

// deepMerge merges plain objects as @typescript-eslint/rule-tester's
// deepMerge does.
function deepMerge(a = {}, b = {}) {
	const out = {...a};
	for (const [k, v] of Object.entries(b)) {
		out[k] = isObject(v) && isObject(out[k]) ? deepMerge(out[k], v) : v;
	}
	return out;
}

// nearestTsconfig is the tsconfig.json that a project service uses for a
// file in a folder: the one in the folder or the nearest folder above it.
function nearestTsconfig(folder) {
	for (let dir = folder; ; dir = path.dirname(dir)) {
		const file = path.join(dir, 'tsconfig.json');
		if (fs.existsSync(file)) {
			return file;
		}
		if (path.dirname(dir) === dir) {
			throw new Error(`no tsconfig.json for ${folder}`);
		}
	}
}

// projectCompilerOptions reads the compiler options of the tsconfig that
// a case's `project` names.
function projectCompilerOptions(parserOptions) {
	const file = path.resolve(parserOptions.tsconfigRootDir || process.cwd(), parserOptions.project);
	const config = ts.readConfigFile(file, ts.sys.readFile);
	const parsed = ts.parseJsonConfigFileContent(config.config, ts.sys, path.dirname(file));
	return parsed.options;
}

// typedCase returns the recorder of a case of a rule that requires type
// information: the parser options of createRuleTesterWithTypes
// (tsconfigRootDir, and projectService unless the tester names a project)
// under those of the case, with the file in the fixtures folder. ruleName
// is the plugin's name of the rule; a test may give its run another name
// (prefer-optional-chain-and-boolean).
function typedCase(ruleName, testerParserOptions = {}, testParserOptions, filename) {
	const parserOptions = deepMerge(deepMerge(baseParserOptions, {ecmaVersion: 'latest', sourceType: 'module'}), testParserOptions);
	parserOptions.tsconfigRootDir ??= typedFixturesDir;
	parserOptions.projectService = testParserOptions.projectService ?? !testerParserOptions.project;
	if (!parserOptions.projectService) {
		delete parserOptions.projectService;
	}
	const file = path.join(parserOptions.tsconfigRootDir, filename);
	const recordedParserOptions = {...parserOptions};
	delete recordedParserOptions.tsconfigRootDir;
	return (item, valid, run, caseLanguageOptions) => {
		const languageOptions = {
			...run.config.languageOptions,
			...caseLanguageOptions,
			parser: tsParser,
			parserOptions,
		};
		const linter = new Linter({cwd: typedFixturesDir});
		let messages = [];
		let error;
		try {
			messages = linter.verify(item.code, {
				files: ['**/*.*', '**/*'],
				plugins: {'@typescript-eslint': plugin},
				rules: {['@typescript-eslint/' + ruleName]: ['error', ...(item.options || [])]},
				languageOptions,
				settings: item.settings || run.config.settings || {},
				linterOptions: {reportUnusedDisableDirectives: 'off'},
			}, file);
		} catch (e) {
			error = e.message.split('\n')[0];
		}
		const globals = Object.entries(languageOptions.globals || {}).map(([name, value]) => ({name, value: String(value)}));
		return {
			valid,
			name: item.name,
			code: item.code,
			options: item.options || [],
			parser: 'typescript',
			sourceType: parserOptions.sourceType,
			filename: path.relative(typedFixturesDir, file),
			parserOptions: recordedParserOptions,
			globals: globals.length ? globals : undefined,
			settings: item.settings || run.config.settings,
			error,
			messages: messages.map(describeMessage),
		};
	};
}

function describeMessage(m) {
	return {
		ruleId: m.ruleId,
		fatal: Boolean(m.fatal),
		message: m.message,
		line: m.line,
		column: m.column,
		endLine: m.endLine ?? null,
		endColumn: m.endColumn ?? null,
		fix: describeFix(m.fix),
		suggestions: (m.suggestions || []).map(s => ({desc: s.desc, fix: describeFix(s.fix)})),
	};
}

function testFilesOf(rule) {
	const file = path.join(testsDir, 'rules', rule + '.test.ts');
	const dir = path.join(testsDir, 'rules', rule);
	const files = [];
	if (fs.existsSync(file)) {
		files.push(file);
	}
	const walk = (d) => {
		for (const f of fs.readdirSync(d).sort()) {
			const p = path.join(d, f);
			if (fs.statSync(p).isDirectory()) {
				walk(p);
			} else if (f.endsWith('.test.ts')) {
				files.push(p);
			}
		}
	};
	if (fs.existsSync(dir) && fs.statSync(dir).isDirectory()) {
		walk(dir);
	}
	return files;
}

fs.mkdirSync(outputFolder, {recursive: true});
for (const arg of ruleNames) {
	const [ruleName, casesFile] = arg.split(':');
	const outputDir = casesFile ? path.join(outputFolder, 'extra') : outputFolder;
	fs.mkdirSync(outputDir, {recursive: true});
	const rule = plugin.rules[ruleName];
	if (!rule) {
		throw new Error('no rule ' + ruleName);
	}
	const typedRule = Boolean(rule.meta.docs?.requiresTypeChecking);
	currentFixturesDir = typedRule ? typedFixturesDir : fixturesDir;
	const cases = [];
	let skipped = 0;
	const reasons = {};
	const skip = (reason) => {
		skipped++;
		reasons[reason] = (reasons[reason] || 0) + 1;
	};
	for (const testFile of casesFile ? [path.resolve(casesFile)] : testFilesOf(ruleName)) {
		runs = [];
		if (casesFile) {
			const tests = require(testFile)[ruleName] || {};
			const config = typedRule ? {withTypes: true, languageOptions: {parserOptions: {}}} : {};
			runs.push({rule, ruleName, config, valid: tests.valid || [], invalid: tests.invalid || []});
		} else {
			require(testFile);
		}
		for (const run of runs) {
			const all = [...run.valid.map(c => ({c, valid: true})), ...run.invalid.map(c => ({c, valid: false}))];
			if (run.rule !== rule) {
				all.forEach(() => skip('a rule other than the plugin rule'));
				continue;
			}
			for (const {c, valid} of all) {
				const item = typeof c === 'string' ? {code: c} : c;
				const caseLanguageOptions = item.languageOptions || {};
				if (run.config.languageOptions?.parser || caseLanguageOptions.parser) {
					skip('another parser');
					continue;
				}
				if (item.skip) {
					skip('marked skip');
					continue;
				}
				const testParserOptions = deepMerge(run.config.languageOptions?.parserOptions, caseLanguageOptions.parserOptions);
				let filename = item.filename ?? (testParserOptions.ecmaFeatures?.jsx ? 'react.tsx' : 'file.ts');
				if (typedRule && (run.config.withTypes || testParserOptions.project || testParserOptions.projectService)) {
					const typed = typedCase(ruleName, run.config.languageOptions?.parserOptions, testParserOptions, filename);
					cases.push(typed(item, valid, run, caseLanguageOptions));
					continue;
				}
				const parserOptions = deepMerge(deepMerge(baseParserOptions, {ecmaVersion: 'latest', sourceType: 'module'}), testParserOptions);
				const recordedParserOptions = {...parserOptions};
				if (parserOptions.project || parserOptions.projectService) {
					// The checkout's fixtures set stableTypeOrdering, which
					// TypeScript 5.9 rejects; the copy does not.
					if (parserOptions.tsconfigRootDir?.startsWith(fixturesDir)) {
						parserOptions.tsconfigRootDir = typedFixturesDir + parserOptions.tsconfigRootDir.slice(fixturesDir.length);
					}
					filename = path.join(parserOptions.tsconfigRootDir || process.cwd(), filename);
					const compilerOptions = projectCompilerOptions({
						...parserOptions,
						project: parserOptions.project ?? nearestTsconfig(path.dirname(filename)),
					});
					recordedParserOptions.emitDecoratorMetadata = compilerOptions.emitDecoratorMetadata === true;
					recordedParserOptions.experimentalDecorators = compilerOptions.experimentalDecorators === true;
					delete recordedParserOptions.project;
					delete recordedParserOptions.tsconfigRootDir;
				}
				delete recordedParserOptions.projectService;
				const languageOptions = {
					...run.config.languageOptions,
					...caseLanguageOptions,
					parser: tsParser,
					parserOptions,
				};
				const linter = new Linter({cwd: parserOptions.project ? path.dirname(filename) : process.cwd()});
				let messages = [];
				let error;
				try {
					messages = linter.verify(item.code, {
						files: ['**/*.*', '**/*'],
						plugins: {'@typescript-eslint': plugin},
						rules: {['@typescript-eslint/' + ruleName]: ['error', ...(item.options || [])]},
						languageOptions,
						settings: item.settings || run.config.settings || {},
						linterOptions: {reportUnusedDisableDirectives: 'off'},
					}, filename);
				} catch (e) {
					error = e.message.split('\n')[0];
				}
				const globals = Object.entries(languageOptions.globals || {}).map(([name, value]) => ({name, value: String(value)}));
				cases.push({
					valid,
					name: item.name,
					code: item.code,
					options: item.options || [],
					parser: 'typescript',
					sourceType: parserOptions.sourceType,
					filename: path.isAbsolute(filename) ? path.basename(filename) : filename,
					parserOptions: recordedParserOptions,
					globals: globals.length ? globals : undefined,
					settings: item.settings || run.config.settings,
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
	}
	fs.writeFileSync(path.join(outputDir, ruleName + '.json'), JSON.stringify({rule: '@typescript-eslint/' + ruleName, skipped, skippedReasons: reasons, cases}, null, 1) + '\n');
	console.log(`${ruleName}: ${cases.length} cases, ${skipped} left out ${JSON.stringify(reasons)}`);
}
