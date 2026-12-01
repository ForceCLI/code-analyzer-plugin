#!/usr/bin/env node
// Extracts the RuleTester cases of eslint-plugin-jest's rule tests
// (src/rules/__tests__ at tag v29.16.0, TypeScript sources transpiled with
// the installed typescript package) and records what the installed
// eslint-plugin-jest 29.16.0 reports for each case in ESLint 9.39.5 with
// the parser options of code analyzer's LWC configuration
// (@babel/eslint-parser), as the expected values of the Go rules' tests.
//
// Usage:
//   node extract-jest-rule-cases.js <node_modules folder> <eslint-plugin-jest checkout> <dedent package folder> <output folder> <rule>...
//
// The tests use the dedent package, which code analyzer does not install;
// <dedent package folder> is an unpacked copy of it (dedent 1.6.0). Cases
// with a parser other than espree (the TypeScript cases) are left out. An
// argument "<rule>:<file>" records the cases of the rule that <file>
// exports ({<rule>: {valid, invalid}}) in <output folder>/extra/<rule>.json.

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
const plugin = require(resolveInstalled('eslint-plugin-jest'));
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
const detectModule = require(path.join(path.dirname(resolveInstalled('eslint-plugin-jest/package.json')), 'lib/rules/utils/detectJestVersion.js'));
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
		};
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
	let skipped = 0;
	for (const run of runs) {
		detectModule.detectJestVersion = run.detectJestVersion || realDetectJestVersion;
		const all = [...run.valid.map(c => ({c, valid: true})), ...run.invalid.map(c => ({c, valid: false}))];
		for (const {c, valid} of all) {
			const item = typeof c === 'string' ? {code: c} : c;
			if (otherParser(run.config) || otherParser(item)) {
				skipped++;
				continue;
			}
			const linter = new Linter({cwd: process.cwd()});
			let messages = [];
			let error;
			try {
				messages = linter.verify(item.code, {
					files: ['**/*'],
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
				}, item.filename || 'test.js');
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
				filename: item.filename,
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
}
