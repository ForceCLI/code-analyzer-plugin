#!/usr/bin/env node
// Extracts the RuleTester cases of eslint-plugin-jest's rule tests
// (src/rules/__tests__ at tag v29.16.0, TypeScript sources transpiled with
// the installed typescript package) and records what the eslint-plugin-jest
// 29.16.0 that code analyzer loads reports for each case in ESLint 9.39.5 with
// the parser options of code analyzer's LWC configuration
// (@babel/eslint-parser), as the expected values of the Go rules' tests.
//
// Usage:
//   node extract-jest-rule-cases.js <node_modules folder> <eslint-plugin-jest checkout> <dedent package folder> <output folder> <rule>...
//
// The tests use the dedent package, which code analyzer does not install;
// <dedent package folder> is an unpacked copy of it (dedent 1.6.0). Cases
// with a parser other than espree (the TypeScript cases) are left out of
// <rule>.json and counted as skipped there. An
// argument "<rule>:<file>" records the cases of the rule that <file>
// exports ({<rule>: {valid, invalid}}) in <output folder>/extra/<rule>.json.
//
// The cases with @typescript-eslint/parser are recorded in
// <output folder>/typescript/<rule>.json, in the form of
// extract-tseslint-rule-cases.js's cases: parsed with the parser options
// of code analyzer's .ts configuration without projectService,
// overridden by those of the test and of the case, as file.ts unless the
// case names a file. The tests of rules that require type information
// name the project ./tsconfig.json of the tests' fixtures folder; those
// cases are linted as files of <output folder>/typed/fixtures, a copy of
// src/rules/__tests__/fixtures that the Go tests use too, and recorded
// with the file name relative to that folder and the parser option
// `project`. A case whose file is in src/rules/__tests__ (the tests of
// valid-mock-module-path name the test file, next to the fixtures
// folder) is linted as the file of the same path in <output folder>/typed
// and recorded with the path relative to that folder.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

const [nodeModules, checkout, dedentDir, outputFolder, ...ruleNames] = process.argv.slice(2);
if (!nodeModules || !checkout || !dedentDir || !outputFolder || ruleNames.length === 0) {
	console.error('usage: node extract-jest-rule-cases.js <node_modules folder> <eslint-plugin-jest checkout> <dedent package folder> <output folder> <rule>...');
	process.exit(2);
}

const resolveInstalled = (request) => require.resolve(request, {paths: [nodeModules]});
const eslintDir = path.dirname(resolveInstalled('eslint/package.json'));
const {Linter} = require(path.join(eslintDir, 'lib/api.js'));
const babelParser = require(resolveInstalled('@babel/eslint-parser'));
// The eslint engine takes the jest plugin from @salesforce/eslint-config-lwc's
// configurations, so the plugin is the copy that package resolves. In 5.17.0
// that is node_modules/eslint-plugin-jest (29.16.0), not the engine's own
// node_modules/eslint-plugin-jest (29.17.2), which nothing loads.
const jestPluginDir = path.dirname(require.resolve('eslint-plugin-jest/package.json', {paths: [path.dirname(resolveInstalled('@salesforce/eslint-config-lwc/package.json'))]}));
const plugin = require(jestPluginDir);
const ts = require(resolveInstalled('typescript'));
const dedent = require(path.resolve(dedentDir, 'dist/dedent.js'));
const espreePath = require.resolve('espree', {paths: [eslintDir]});

const jsOptions = JSON.parse(fs.readFileSync(path.join(__dirname, '../../language_options.json'), 'utf8'))['.js'];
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

// The tests of no-deprecated-functions mock utils/detectJestVersion with
// jest.mock and set the mock's result in beforeEach hooks of describe
// blocks. detectMock stands for the mocked function; each run records
// the implementation the hooks of its blocks give it, and the cases of
// the run are linted with the installed plugin's detectJestVersion
// replaced by that implementation. Each such case records the result as
// detectedJestVersion (or detectJestVersionError).
const detectModule = require(path.join(jestPluginDir, 'lib/rules/utils/detectJestVersion.js'));
const realDetectJestVersion = detectModule.detectJestVersion;
const detectMock = {
	implementation: undefined,
	mockReturnValue(value) {
		this.implementation = () => value;
	},
	mockImplementation(fn) {
		this.implementation = fn;
	},
};
const hookFrames = [[]];
const withFrame = (fn) => {
	hookFrames.push([]);
	try {
		fn();
	} finally {
		hookFrames.pop();
	}
};
if (globalThis.jest === undefined) {
	globalThis.jest = {mock: () => {}};
}
if (globalThis.describe === undefined) {
	globalThis.describe = (name, fn) => withFrame(fn);
	globalThis.describe.each = (table) => (name, fn) => table.forEach((value) => withFrame(() => fn(value)));
	globalThis.beforeEach = (fn) => hookFrames[hookFrames.length - 1].push(fn);
	globalThis.it = () => {};
}
// The tests of the rules that require type information declare
// afterAll hooks in describe blocks of tests that the recording does not
// run.
globalThis.afterAll ??= () => {};

let runs = [];
class FakeRuleTester {
	constructor(config) {
		this.config = config || {};
	}
	run(name, rule, tests) {
		detectMock.implementation = undefined;
		hookFrames.flat().forEach((hook) => hook());
		runs.push({config: this.config, valid: tests.valid || [], invalid: tests.invalid || [], detectJestVersion: detectMock.implementation});
	}
}

const testsDir = path.join(path.resolve(checkout), 'src', 'rules', '__tests__');
Module._extensions['.ts'] = function (module, filename) {
	const source = fs.readFileSync(filename, 'utf8');
	const output = ts.transpileModule(source, {
		compilerOptions: {module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true},
		fileName: filename,
	});
	// Cases name parsers by require.resolve; the TypeScript parser is
	// resolved from the installed packages.
	module._compile(output.outputText.replace(/require\.resolve\(/g, 'globalThis.tryResolve('), filename);
};
globalThis.tryResolve = (request) => {
	try {
		return resolveInstalled(request);
	} catch {
		return request;
	}
};

const realLoad = Module._load;
Module._load = function (request, parent, isMain) {
	if (request === 'dedent') {
		return dedent;
	}
	if (request === '../utils/detectJestVersion' && parent && parent.filename.startsWith(testsDir)) {
		return {detectJestVersion: detectMock};
	}
	if (request === './test-utils') {
		return {
			FlatCompatRuleTester: FakeRuleTester,
			espreeParser: espreePath,
			usingFlatConfig: true,
			getFixturesRootDir: () => path.join(testsDir, 'fixtures'),
			// The rules that require type information name their fixture
			// file through createRuleRequirerTester.
			createRuleRequirerTester: (rulePath, depName, fixtureFilename) => ({
				TSESLintPluginRef: {throwWhenRequiring: false},
				requireRule: () => ({}),
				withFixtureFilename: (cases) => cases.map((c) => ({filename: fixtureFilename, ...(typeof c === 'string' ? {code: c} : c)})),
			}),
		};
	}
	if (request === '../utils' && parent && parent.filename.startsWith(testsDir)) {
		return require(path.join(jestPluginDir, 'lib/rules/utils'));
	}
	if (request.startsWith('../') && parent && parent.filename.startsWith(testsDir)) {
		return {default: {}};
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

// otherParser reports whether a tester configuration or case names a
// parser other than espree.
function otherParser(config) {
	const parser = config.parser ?? config.languageOptions?.parser;
	return parser !== undefined && parser !== espreePath;
}

const tsParserPath = globalThis.tryResolve('@typescript-eslint/parser');
const typedDir = path.join(path.resolve(outputFolder), 'typed');
const typedFixturesDir = path.join(typedDir, 'fixtures');

// typedCopy returns the path in <output folder>/typed of a file of
// src/rules/__tests__, copying the tests' fixtures folder there first.
function typedCopy(file) {
	if (!fs.existsSync(typedFixturesDir)) {
		fs.cpSync(path.join(testsDir, 'fixtures'), typedFixturesDir, {recursive: true});
	}
	return path.join(typedDir, path.relative(testsDir, file));
}

function inTestsDir(file) {
	return typeof file === 'string' && path.isAbsolute(file) && file.startsWith(testsDir + path.sep);
}

function isObject(v) {
	return v !== null && typeof v === 'object' && !Array.isArray(v);
}

function deepMerge(a = {}, b = {}) {
	const out = {...a};
	for (const [k, v] of Object.entries(b)) {
		out[k] = isObject(v) && isObject(out[k]) ? deepMerge(out[k], v) : v;
	}
	return out;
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

const tsBaseParserOptions = {...JSON.parse(fs.readFileSync(path.join(__dirname, '../../language_options.json'), 'utf8'))['.ts'].parserOptions};
delete tsBaseParserOptions.projectService;

// isTypeScriptParser reports whether a tester configuration or case names
// @typescript-eslint/parser.
function isTypeScriptParser(config) {
	const parser = config.parser ?? config.languageOptions?.parser;
	return parser === tsParserPath;
}

// parserOptionsOf returns the parser options of a tester configuration or
// case in either configuration format, with sourceType and ecmaVersion.
function parserOptionsOf(config) {
	const options = {...(config.parserOptions || {}), ...(config.languageOptions?.parserOptions || {})};
	for (const key of ['sourceType', 'ecmaVersion']) {
		if (config.languageOptions?.[key] !== undefined) {
			options[key] = config.languageOptions[key];
		}
	}
	return options;
}

// recordTypeScriptCase lints a case with @typescript-eslint/parser.
function recordTypeScriptCase(ruleName, run, item, valid) {
	const parserOptions = deepMerge(deepMerge(deepMerge(tsBaseParserOptions, {sourceType: 'module'}), parserOptionsOf(run.config)), parserOptionsOf(item));
	let filename = item.filename || 'file.ts';
	let cwd = process.cwd();
	let recordedFilename = filename;
	if (parserOptions.project) {
		if (inTestsDir(parserOptions.tsconfigRootDir)) {
			parserOptions.tsconfigRootDir = typedCopy(parserOptions.tsconfigRootDir);
		}
		if (inTestsDir(filename)) {
			filename = typedCopy(filename);
		}
		cwd = typedFixturesDir;
		recordedFilename = path.relative(typedFixturesDir, filename);
	}
	const recordedParserOptions = {...parserOptions};
	delete recordedParserOptions.tsconfigRootDir;
	if (parserOptions.project) {
		// The project is recorded relative to the fixtures folder (a case
		// of no-unnecessary-assertion names the folder unstrict as its
		// tsconfigRootDir).
		recordedParserOptions.project = path.relative(typedFixturesDir, path.resolve(parserOptions.tsconfigRootDir || typedFixturesDir, parserOptions.project));
	}
	const linter = new Linter({cwd});
	let messages = [];
	let error;
	try {
		messages = linter.verify(item.code, {
			files: ['**/*.*', '**/*'],
			plugins: {jest: plugin},
			rules: {['jest/' + ruleName]: ['error', ...(item.options || [])]},
			languageOptions: {
				parser: require(tsParserPath),
				parserOptions,
				globals: item.languageOptions?.globals || {},
			},
			settings: item.settings || {},
			linterOptions: {reportUnusedDisableDirectives: 'off'},
		}, filename);
	} catch (e) {
		error = e.message.split('\n')[0];
	}
	return {
		valid,
		code: item.code,
		options: item.options || [],
		parser: 'typescript',
		sourceType: parserOptions.sourceType,
		filename: recordedFilename,
		parserOptions: recordedParserOptions,
		settings: item.settings,
		error,
		messages: messages.map(describeMessage),
	};
}

for (const arg of ruleNames) {
	runs = [];
	const [ruleName, casesFile] = arg.split(':');
	let outputDir = outputFolder;
	if (casesFile) {
		const tests = require(path.resolve(casesFile))[ruleName] || {};
		runs.push({config: {}, valid: tests.valid || [], invalid: tests.invalid || []});
		outputDir = path.join(outputFolder, 'extra');
	} else {
		require(path.join(testsDir, ruleName + '.test.ts'));
	}
	fs.mkdirSync(outputDir, {recursive: true});
	const rule = plugin.rules[ruleName];
	const cases = [];
	const typeScriptCases = [];
	let skipped = 0;
	for (const run of runs) {
		detectModule.detectJestVersion = run.detectJestVersion || realDetectJestVersion;
		const all = [...run.valid.map(c => ({c, valid: true})), ...run.invalid.map(c => ({c, valid: false}))];
		for (const {c, valid} of all) {
			const item = typeof c === 'string' ? {code: c} : c;
			if (otherParser(run.config) || otherParser(item)) {
				skipped++;
				const itemParser = item.parser ?? item.languageOptions?.parser;
				if (itemParser !== undefined ? isTypeScriptParser(item) : isTypeScriptParser(run.config)) {
					typeScriptCases.push(recordTypeScriptCase(ruleName, run, item, valid));
				}
				continue;
			}
			let lintedFilename = item.filename || 'test.js';
			let recordedFilename = item.filename;
			let cwd = process.cwd();
			if (inTestsDir(item.filename)) {
				lintedFilename = typedCopy(item.filename);
				recordedFilename = path.relative(typedDir, lintedFilename);
				cwd = typedDir;
			} else if (item.filename && path.isAbsolute(item.filename)) {
				// RuleTester lints a file with an absolute path from the
				// root of its path.
				cwd = path.parse(item.filename).root;
			}
			const linter = new Linter({cwd});
			let messages = [];
			let error;
			try {
				messages = linter.verify(item.code, {
					// RuleTester lints a file of any extension (no-large-snapshots
					// names .jsx and .snap files).
					files: ['**/*.*', '**/*'],
					plugins: {jest: plugin},
					rules: {['jest/' + ruleName]: ['error', ...(item.options || [])]},
					languageOptions: {
						ecmaVersion: jsOptions.ecmaVersion,
						sourceType: 'module',
						parser: babelParser,
						parserOptions,
						globals: item.languageOptions?.globals || {},
					},
					settings: item.settings || {},
					linterOptions: {reportUnusedDisableDirectives: 'off'},
				}, lintedFilename);
			} catch (e) {
				error = e.message.split('\n')[0];
			}
			let detectedJestVersion;
			let detectJestVersionError;
			if (run.detectJestVersion) {
				try {
					detectedJestVersion = run.detectJestVersion();
				} catch (e) {
					detectJestVersionError = e.message;
				}
			}
			cases.push({
				valid,
				code: item.code,
				options: item.options || [],
				parser: 'babel',
				filename: recordedFilename,
				settings: item.settings,
				detectedJestVersion,
				detectJestVersionError,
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
	fs.writeFileSync(path.join(outputDir, ruleName + '.json'), JSON.stringify({rule: 'jest/' + ruleName, skipped, cases}, null, 1) + '\n');
	console.log(`${ruleName}: ${cases.length} cases, ${skipped} with other parsers left out`);
	if (typeScriptCases.length > 0) {
		fs.mkdirSync(path.join(outputDir, 'typescript'), {recursive: true});
		fs.writeFileSync(path.join(outputDir, 'typescript', ruleName + '.json'), JSON.stringify({rule: 'jest/' + ruleName, skipped: 0, skippedReasons: {}, cases: typeScriptCases}, null, 1) + '\n');
		console.log(`${ruleName}: ${typeScriptCases.length} cases with @typescript-eslint/parser`);
	}
}
