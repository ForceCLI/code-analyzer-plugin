#!/usr/bin/env node
// Records what the React Compiler rules of the installed
// eslint-plugin-react-hooks 7.1.1 report, as the expected values of the
// tests of package reactcompiler. Every case is linted with ESLint 9.39.5's
// Linter, all 27 rules of the plugin other than rules-of-hooks and
// exhaustive-deps turned on, and the parser and parser options that code
// analyzer's base configuration gives a file of the case's extension
// (language_options.json):
//
//   - .js, .jsx, .mjs, .cjs and other extensions: @babel/eslint-parser with
//     @babel/preset-react, as extract-react-rule-cases.js configures it;
//   - .ts and .tsx: @typescript-eslint/parser without projectService (no
//     compiler rule needs type information).
//
// The compiler itself parses the file again with hermes-parser or
// @babel/parser, chosen by the same extension. A case's filename is
// <ROOT>/<name>, an absolute path as code analyzer passes it, because the
// compiler's messages for .ts and .tsx files contain it; the Go tests pass
// the recorded filename.
//
// Each case is recorded in one or more runs. A run gives the options of the
// 26 compiler rules (component-hook-factories, whose schema is empty, gets
// none), the messages ESLint gives (rule ID, message, location, fix and
// suggestions with their fixes), or the first line of the error ESLint
// throws, for example when an option is invalid and a rule's create
// function throws.
//
// With --without-upstream-bugs[=<bug>,...] (the first argument), the
// plugin is the installed bundle with the upstream bugs that package
// reactcompiler does not reproduce removed (all of them, or the named
// ones; UPSTREAM_BUGS in react-compiler-recording.js). The output gives
// the messages the port is expected to report; where they differ from the
// recorded upstream messages, testdata/differences.json documents the
// case (react-compiler-differences.js).
//
// Usage:
//   node extract-react-compiler-cases.js <node_modules folder> <compiler dist/index.js> fixtures <fixtures folder> <output file>
//   node extract-react-compiler-cases.js <node_modules folder> <compiler dist/index.js> tests <output file> <test file>...
//
// <node_modules folder> is code analyzer's node_modules folder. <compiler
// dist/index.js> is the build of build-react-compiler.sh, used for
// parseConfigPragmaForTests and for the names of the rules of the error
// categories (LintRules).
//
// "fixtures" records every input of the compiler's fixture folder
// (compiler/packages/babel-plugin-react-compiler/src/__tests__/fixtures/compiler),
// named by its path relative to that folder. The first run has no options.
// When the fixture's first line holds a pragma that sets an option (for
// example "// @validateNoCapitalizedCalls @compilationMode:\"all\""), a
// second run has that pragma as the rules' options: the plugin and
// environment options of parseConfigPragmaForTests(firstLine, {compilationMode:
// 'infer'}) that differ from those of an empty pragma.
//
// "tests" records the RuleTester cases of test files: the plugin's tests
// (packages/eslint-plugin-react-hooks/__tests__/ReactCompilerRule*-test.ts
// and compiler/packages/eslint-plugin-react-compiler/__tests__/*-test.ts,
// TypeScript, compiled with the typescript package of <node_modules folder>)
// and cases written for this port (testdata/cases/<rule>.js, which
// require('eslint') and require('eslint-plugin-react-hooks')). Each case has
// one run with the case's options. A case without a filename gets
// test.js; cases that the tests run with a Flow parser (hermes-eslint) are
// recorded with code analyzer's parser all the same, and the recording
// shows whether it can parse them. The case records the test file, the
// rule the test runs, the case's name, whether it is valid, and the parser
// the test uses.
//
// The output file is a JSON object {plugin, compilerCommit, root, rules,
// cases}; each case has name, filename, parser (the ESLint parser,
// "babel" or "typescript"), code and runs ({options, error, messages}),
// and a fixture with a pragma has pragma (its first line). The script
// prints the number of messages of each rule for each run index.
//
// Package reactcompiler's files are made with ($W is the work folder of
// build-react-compiler.sh, $N code analyzer's node_modules folder, $D
// $W/compiler/packages/babel-plugin-react-compiler/dist/index.js):
//
//   node extract-react-compiler-cases.js $N $D fixtures \
//     $W/compiler/packages/babel-plugin-react-compiler/src/__tests__/fixtures/compiler \
//     ../reactcompiler/testdata/fixtures.json
//   node extract-react-compiler-cases.js $N $D tests ../reactcompiler/testdata/plugin-tests.json \
//     $W/packages/eslint-plugin-react-hooks/__tests__/ReactCompilerRule*-test.ts \
//     $W/compiler/packages/eslint-plugin-react-compiler/__tests__/*-test*.ts
//   node extract-react-compiler-cases.js $N $D tests ../reactcompiler/testdata/port-cases.json \
//     ../reactcompiler/testdata/cases/*.js

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');
const util = require('node:util');
const rec = require('./react-compiler-recording.js');

process.env.CI = '1';

const argv = process.argv.slice(2);
const withoutBugs = rec.upstreamBugsOption(argv);
const [nodeModules, compilerDist, mode, ...rest] = argv;
if (!nodeModules || !compilerDist || !['fixtures', 'tests'].includes(mode) ||
	(mode === 'fixtures' && rest.length !== 2) || (mode === 'tests' && rest.length < 2)) {
	console.error('usage: node extract-react-compiler-cases.js [--without-upstream-bugs[=<bug>,...]] <node_modules folder> <compiler dist/index.js> fixtures <fixtures folder> <output file>');
	console.error('       node extract-react-compiler-cases.js [--without-upstream-bugs[=<bug>,...]] <node_modules folder> <compiler dist/index.js> tests <output file> <test file>...');
	process.exit(2);
}

const packages = rec.installed(nodeModules);
if (withoutBugs.length > 0) {
	packages.pluginModule = rec.loadPlugin(nodeModules, withoutBugs);
	packages.plugin = packages.pluginModule.rules ? packages.pluginModule : packages.pluginModule.default;
}
const {eslintApi, plugin, pluginModule} = packages;
const {Linter} = eslintApi;
const compiler = rec.loadCompiler(nodeModules, compilerDist);
const ROOT = rec.ROOT;

const CLASSIC = new Set(['rules-of-hooks', 'exhaustive-deps']);
const DEPRECATED = 'component-hook-factories';
const compilerRules = Object.keys(plugin.rules).filter((name) => !CLASSIC.has(name) && name !== DEPRECATED);
if (compilerRules.length !== 26) {
	throw new Error(`expected 26 compiler rules, found ${compilerRules.length}`);
}
const ruleIds = [...compilerRules, DEPRECATED].map((name) => 'react-hooks/' + name).sort();

const languageOptionsFor = (filename) => rec.eslintLanguageOptions(packages, filename);

function describeFix(fix) {
	return fix ? {range: fix.range, text: fix.text} : null;
}

// lint runs ESLint on one case and returns its run record.
function lint(code, filename, options) {
	const linter = new Linter({cwd: ROOT});
	const rules = {};
	for (const name of compilerRules) {
		rules['react-hooks/' + name] = ['error', ...options];
	}
	rules['react-hooks/' + DEPRECATED] = 'error';
	const config = {
		files: ['**/*', '**/*.*'],
		plugins: {'react-hooks': plugin},
		rules,
		languageOptions: languageOptionsFor(filename).languageOptions,
		linterOptions: {reportUnusedDisableDirectives: 'off'},
	};
	let messages = [];
	let error;
	try {
		messages = linter.verify(code, config, filename);
	} catch (e) {
		error = String(e.message).split('\n')[0];
	}
	return {
		options,
		error,
		messages: messages.map((m) => ({
			ruleId: m.ruleId,
			fatal: Boolean(m.fatal),
			message: m.message,
			line: m.line,
			column: m.column,
			endLine: m.endLine ?? null,
			endColumn: m.endColumn ?? null,
			fix: describeFix(m.fix),
			suggestions: (m.suggestions || []).map((s) => ({desc: s.desc, fix: describeFix(s.fix)})),
		})),
	};
}

// pragmaOptions converts the pragma of a fixture's first line to rule
// options: the options that differ from those of an empty pragma. It
// returns null when the pragma sets no option.
function pragmaOptions(firstLine) {
	const defaults = {compilationMode: 'infer'};
	const base = compiler.parseConfigPragmaForTests('', defaults);
	let parsed;
	try {
		parsed = compiler.parseConfigPragmaForTests(firstLine, defaults);
	} catch (e) {
		return {error: String(e.message).split('\n')[0]};
	}
	const options = {};
	for (const key of Object.keys(parsed)) {
		if (key !== 'environment' && !util.isDeepStrictEqual(parsed[key], base[key])) {
			options[key] = parsed[key];
		}
	}
	const environment = {};
	for (const key of Object.keys(parsed.environment)) {
		if (!util.isDeepStrictEqual(parsed.environment[key], base.environment[key])) {
			environment[key] = parsed.environment[key];
		}
	}
	if (Object.keys(environment).length > 0) {
		options.environment = environment;
	}
	if (Object.keys(options).length === 0) {
		return null;
	}
	if (!util.isDeepStrictEqual(JSON.parse(JSON.stringify(options)), options)) {
		return {error: 'options are not JSON: ' + util.inspect(options)};
	}
	return {options};
}

function summarize(cases) {
	const summary = [];
	const runCount = Math.max(0, ...cases.map((c) => c.runs.length));
	for (let i = 0; i < runCount; i++) {
		const perRule = {};
		let runs = 0, fatal = 0, withMessages = 0, suggestions = 0, errors = 0;
		for (const c of cases) {
			const run = c.runs[i];
			if (!run) {
				continue;
			}
			runs++;
			if (run.error) {
				errors++;
				continue;
			}
			if (run.messages.some((m) => m.fatal)) {
				fatal++;
				continue;
			}
			if (run.messages.length) {
				withMessages++;
			}
			for (const m of run.messages) {
				perRule[m.ruleId] = (perRule[m.ruleId] || 0) + 1;
				suggestions += m.suggestions.length;
			}
		}
		const sorted = Object.fromEntries(Object.entries(perRule).sort((a, b) => b[1] - a[1] || (a[0] < b[0] ? -1 : 1)));
		summary.push({run: i, runs, errors, fatal, withMessages, suggestions, perRule: sorted});
	}
	return summary;
}

function writeOutput(outputFile, extra, cases) {
	const out = {
		plugin: 'eslint-plugin-react-hooks@' + packages.pluginVersion,
		compilerCommit: rec.COMPILER_COMMIT,
		root: ROOT,
		rules: ruleIds,
		...extra,
		cases,
	};
	fs.mkdirSync(path.dirname(path.resolve(outputFile)), {recursive: true});
	fs.writeFileSync(outputFile, JSON.stringify(out, null, 1) + '\n');
	console.log(JSON.stringify({file: outputFile, cases: cases.length, summary: summarize(cases)}, null, 1));
}

// Fixtures.

function recordFixtures(folder, outputFile) {
	const cases = [];
	for (const name of rec.listSources(folder)) {
		const code = fs.readFileSync(path.join(folder, name), 'utf8');
		const filename = ROOT + '/' + name;
		const c = {name, filename, parser: languageOptionsFor(filename).parser, code, runs: [lint(code, filename, [])]};
		// As the snap runner reads the pragma.
		const firstLine = code.substring(0, code.indexOf('\n'));
		const pragma = pragmaOptions(firstLine);
		if (pragma) {
			c.pragma = firstLine;
			if (pragma.error) {
				c.pragmaError = pragma.error;
			} else {
				c.runs.push(lint(code, filename, [pragma.options]));
			}
		}
		cases.push(c);
	}
	writeOutput(outputFile, {fixtures: 'compiler/packages/babel-plugin-react-compiler/src/__tests__/fixtures/compiler'}, cases);
}

// Test files.

let runs = [];
class FakeRuleTester {
	constructor(config) {
		this.config = config || {};
	}
	run(name, rule, tests) {
		runs.push({name, rule, config: this.config, valid: tests.valid || [], invalid: tests.invalid || []});
	}
}
FakeRuleTester.describe = (name, fn) => fn();
FakeRuleTester.it = (name, fn) => fn();
globalThis.describe = (name, fn) => fn();
globalThis.it = (name, fn) => fn && fn();
globalThis.test = globalThis.it;

const typescript = require(packages.resolve('typescript'));
Module._extensions['.ts'] = function (m, filename) {
	const source = fs.readFileSync(filename, 'utf8');
	const out = typescript.transpileModule(source, {
		fileName: filename,
		compilerOptions: {module: typescript.ModuleKind.CommonJS, target: typescript.ScriptTarget.ES2020, esModuleInterop: true},
	});
	m._compile(out.outputText, filename);
};

// The rules of the categories, as the tests name them.
const categoryRule = Object.fromEntries(compiler.LintRules.map((r) => [r.category, r.name]));
const ruleMarker = (name) => ({__rule: name, meta: {}, create: () => ({})});
const allRulesStub = new Proxy({}, {get: (_, name) => (typeof name === 'string' ? {rule: ruleMarker(name)} : undefined)});
const stubs = {
	'babel-plugin-react-compiler/src/CompilerError': {
		ErrorCategory: new Proxy({}, {get: (_, name) => name}),
		getRuleForCategory: (category) => ({name: categoryRule[category]}),
	},
	'regexp.escape': (s) => s.replace(/[\\^$.*+?()[\]{}|]/g, '\\$&'),
};
const parserMarkers = /^(hermes-eslint|@typescript-eslint\/parser(-v\d)?|@babel\/eslint-parser|babel-eslint)$/;

// The stubs apply to requests of the test files, not to those of installed
// packages.
const fromTest = (parent) => Boolean(parent && parent.filename) && !parent.filename.split(path.sep).includes('node_modules');

const realLoad = Module._load;
const resolveForTests = Module._resolveFilename;
Module._resolveFilename = function (request, parent, ...args) {
	if (fromTest(parent) && (request in stubs || parserMarkers.test(request))) {
		return request;
	}
	return resolveForTests.call(this, request, parent, ...args);
};
Module._load = function (request, parent, isMain) {
	if (!fromTest(parent)) {
		return realLoad.call(this, request, parent, isMain);
	}
	if (request in stubs) {
		return stubs[request];
	}
	if (/^eslint(-v\d+)?$/.test(request)) {
		return {...eslintApi, RuleTester: FakeRuleTester};
	}
	if (request === 'eslint-plugin-react-hooks') {
		return {...pluginModule, default: plugin};
	}
	const parentFile = parent.filename;
	if (request.startsWith('.')) {
		const target = path.resolve(path.dirname(parentFile), request).replace(/\.[jt]s$/, '');
		if (/[/\\]src[/\\](shared[/\\]ReactCompiler|rules[/\\]ReactCompilerRule)$/.test(target)) {
			return {allRules: allRulesStub};
		}
		if (/[/\\]src[/\\]index$/.test(target)) {
			return {configs: {recommended: {plugins: {'react-compiler': {rules: {}}}}}};
		}
	}
	return realLoad.call(this, request, parent, isMain);
};

function parserOfTest(config, item) {
	const parser = item.parser || item.languageOptions?.parser || config.parser || config.languageOptions?.parser;
	if (parser == null) {
		return null;
	}
	const name = typeof parser === 'string' ? parser : String(parser.meta?.name || '');
	if (/hermes|flow/.test(name)) {
		return 'hermes-eslint';
	}
	if (/typescript/.test(name)) {
		return '@typescript-eslint/parser';
	}
	if (/babel/.test(name)) {
		return '@babel/eslint-parser';
	}
	return name;
}

function ruleNameOf(rule, runName) {
	if (rule && rule.__rule) {
		return rule.__rule;
	}
	for (const [name, r] of Object.entries(plugin.rules)) {
		if (r === rule) {
			return name;
		}
	}
	return runName;
}

function recordTests(outputFile, testFiles) {
	const cases = [];
	for (const testFile of testFiles) {
		runs = [];
		const resolved = path.resolve(testFile);
		require(resolved);
		const test = path.basename(resolved);
		for (const run of runs) {
			const rule = ruleNameOf(run.rule, run.name);
			const all = [...run.valid.map((c) => ({c, valid: true})), ...run.invalid.map((c) => ({c, valid: false}))];
			for (const {c, valid} of all) {
				const item = typeof c === 'string' ? {code: c} : c;
				const filename = ROOT + '/' + (item.filename || 'test.js');
				cases.push({
					test,
					rule,
					name: item.name,
					valid,
					testParser: parserOfTest(run.config, item),
					filename,
					parser: languageOptionsFor(filename).parser,
					code: item.code,
					runs: [lint(item.code, filename, item.options || [])],
				});
			}
		}
		console.error(`${test}: ${runs.length} runs`);
	}
	writeOutput(outputFile, {}, cases);
}

if (mode === 'fixtures') {
	recordFixtures(path.resolve(rest[0]), rest[1]);
} else {
	recordTests(rest[0], rest.slice(1));
}
