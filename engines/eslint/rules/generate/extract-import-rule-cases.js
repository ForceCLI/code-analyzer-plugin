#!/usr/bin/env node
// Extracts the RuleTester cases of eslint-plugin-import's rule tests
// (tests/src/rules at tag v2.32.0) and records what the installed
// eslint-plugin-import 2.32.0 reports for each case in ESLint 9.39.5 with
// the parser options of code analyzer's LWC configuration
// (@babel/eslint-parser), as the expected values of the Go rules' tests.
//
// Usage:
//   node extract-import-rule-cases.js <node_modules folder> <eslint-plugin-import checkout> <testdata folder> <rule>...
//
// The cases import the fixtures of the checkout's tests/files, which must
// be copied to <testdata folder>/tests/files: the script runs the cases
// with <testdata folder> as the working directory and records file names
// relative to it. Cases with another parser, with "import/parsers"
// settings or with resolvers other than the node resolver are left out.
// It writes <testdata folder>/<rule>.json. An argument "<rule>:<file>"
// records the cases of a file written for this port instead.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

const [nodeModules, checkout, testdata, ...ruleNames] = process.argv.slice(2);
if (!nodeModules || !checkout || !testdata || ruleNames.length === 0) {
	console.error('usage: node extract-import-rule-cases.js <node_modules folder> <eslint-plugin-import checkout> <testdata folder> <rule>...');
	process.exit(2);
}

const testdataDir = path.resolve(testdata);
const checkoutDir = path.resolve(checkout);
process.chdir(testdataDir);

const resolveInstalled = (request) => require.resolve(request, {paths: [nodeModules]});
const eslintDir = path.dirname(resolveInstalled('eslint/package.json'));
const {Linter} = require(path.join(eslintDir, 'lib/api.js'));
const babelParser = require(resolveInstalled('@babel/eslint-parser'));
const plugin = require(resolveInstalled('eslint-plugin-import'));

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

let runs = [];
class FakeRuleTester {
	// config is the configuration of the RuleTester, which RuleTester
	// merges under the configuration of each case: a parser there leaves
	// out the tester's cases, and its settings are the cases' settings.
	constructor(config) {
		this.config = config || {};
	}

	run(name, rule, tests) {
		const config = this.config;
		const withConfig = (c) => {
			if (!config.settings && !config.parser && !config.languageOptions?.parser) {
				return c;
			}
			const item = typeof c === 'string' ? {code: c} : c;
			return {
				...item,
				parser: item.parser || config.parser || config.languageOptions?.parser,
				settings: config.settings ? mergeSettings(config.settings, item.settings) : item.settings,
			};
		};
		runs.push({valid: (tests.valid || []).map(withConfig), invalid: (tests.invalid || []).map(withConfig)});
	}
}

// mergeSettings merges the settings of a case over those of its
// RuleTester, as RuleTester's deep merge of the two configurations does.
function mergeSettings(base, over) {
	if (over === undefined) {
		return base;
	}
	const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
	const out = {...base};
	for (const [key, value] of Object.entries(over)) {
		out[key] = isObject(value) && isObject(out[key]) ? mergeSettings(out[key], value) : value;
	}
	return out;
}

// transformESM rewrites the import and export statements of the test
// sources, which are ES modules, to CommonJS.
function transformESM(code) {
	const exported = [];
	code = code.replace(/^import\s+(['"][^'"]+['"]);?/gm, 'require($1);');
	code = code.replace(/^import\s+([\s\S]*?)\s+from\s+(['"][^'"]+['"]);?/gm, (all, clause, source) => {
		const parts = [];
		let rest = clause.trim();
		const defaultMatch = /^([\w$]+)\s*(,\s*)?/.exec(rest);
		if (defaultMatch && !rest.startsWith('{') && !rest.startsWith('*')) {
			parts.push(`const ${defaultMatch[1]} = (function (m) { return m && m.__esModule ? m.default : m; })(require(${source}));`);
			rest = rest.slice(defaultMatch[0].length);
		}
		const namespaceMatch = /^\*\s+as\s+([\w$]+)/.exec(rest);
		if (namespaceMatch) {
			parts.push(`const ${namespaceMatch[1]} = require(${source});`);
		}
		const namedMatch = /^\{([\s\S]*)\}/.exec(rest);
		if (namedMatch) {
			const names = namedMatch[1].split(',').map(s => s.trim()).filter(Boolean)
				.map(s => s.replace(/\s+as\s+/, ': '));
			parts.push(`const { ${names.join(', ')} } = require(${source});`);
		}
		return parts.join(' ');
	});
	code = code.replace(/^export\s+(function|const|let|class)\s+([\w$]+)/gm, (all, kind, name) => {
		exported.push(name);
		return `${kind} ${name}`;
	});
	// The tests resolve parsers that are not installed; their cases are
	// left out, so an unresolved name stands for itself.
	code = code.replace(/require\.resolve\(/g, 'globalThis.tryResolve(');
	if (exported.length > 0) {
		code += `\nmodule.exports = { ${exported.join(', ')} };\n`;
	}
	return code;
}

// The mocha functions the tests call. A suite's function runs at once,
// with a mocha-like this; describe.skip leaves the suite out. The rule
// tests call RuleTester.run in suites, not in tests: tests (it) do not
// run (no-unused-modules' "with eslint 9+" test installs packages with
// npm). Hooks do not run: the files no-unused-modules' before hooks
// create (tests/files/no-unused-modules/file-added-*.js) are in the
// testdata folder for the whole recording, as they are for the Go tests.
const mochaContext = {timeout() { return this; }, skip() {}, slow() { return this; }};
globalThis.context = globalThis.describe = (name, fn) => fn.call(mochaContext);
globalThis.context.skip = globalThis.describe.skip = () => {};
globalThis.it = () => mochaContext;
globalThis.it.skip = () => mochaContext;
globalThis.before = globalThis.after = globalThis.beforeEach = globalThis.afterEach = () => {};

globalThis.tryResolve = (request) => {
	try {
		return resolveInstalled(request);
	} catch {
		return request;
	}
};

const testsSrc = path.join(checkoutDir, 'tests', 'src') + path.sep;
const realJS = Module._extensions['.js'];
Module._extensions['.js'] = function (module, filename) {
	if (filename.startsWith(testsSrc)) {
		module._compile(transformESM(fs.readFileSync(filename, 'utf8')), filename);
		return;
	}
	return realJS(module, filename);
};

const stubs = {
	'babel-eslint': {},
	'typescript-eslint-parser': {},
	'typescript-eslint-parser/package.json': {version: '0.0.0'},
	// The Flow preset of the tests' Flow parser, whose cases are left out.
	'babel-preset-flow': {},
	// chai is used only in tests (it), which do not run.
	'chai': {expect: () => ({})},
	// The polyfill takes array-likes: a function (getTSParsers, which a
	// test passes uncalled) has length 0 and gives no items.
	'array.prototype.flatmap': (array, fn) => Array.prototype.flatMap.call(array, fn),
};
// The tests' .eslintrc.js (tests/files), which ESLint's legacy
// FileEnumerator loads for no-unused-modules, declares the parser
// babel-eslint, which is not installed; it resolves to the installed
// @babel/eslint-parser.
const realResolveFilename = Module._resolveFilename;
Module._resolveFilename = function (request, ...rest) {
	if (request === 'babel-eslint') {
		return resolveInstalled('@babel/eslint-parser');
	}
	return realResolveFilename.call(this, request, ...rest);
};

const realLoad = Module._load;
Module._load = function (request, parent, isMain) {
	if (Object.hasOwn(stubs, request)) {
		return stubs[request];
	}
	if (request === '../rule-tester') {
		return {RuleTester: FakeRuleTester, usingFlatConfig: true, withoutAutofixOutput: (t) => t};
	}
	// The tests read the messages of the rule they import; they get the
	// installed plugin's rule.
	if (request.startsWith('rules/')) {
		return plugin.rules[request.slice('rules/'.length)] || {};
	}
	const srcRules = path.join(checkoutDir, 'src', 'rules') + path.sep;
	if (request.startsWith('.') && parent && path.resolve(path.dirname(parent.filename), request).startsWith(srcRules)) {
		return plugin.rules[path.basename(request, '.js')] || {};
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

// recordedSettings writes the absolute path of <testdata folder> in
// settings and options (the tests build some paths from process.cwd()) as
// "<testdata>", which the Go tests replace with the folder's path.
function recordedSettings(settings) {
	if (settings === undefined) {
		return undefined;
	}
	return JSON.parse(JSON.stringify(settings, (key, value) => (typeof value === 'string' && value.startsWith(testdataDir) ? '<testdata>' + value.slice(testdataDir.length) : value)));
}

// survivesJSON reports whether a value is the same after a JSON round
// trip: options with Infinity, NaN, undefined or functions are not.
function survivesJSON(value) {
	if (value === undefined) {
		return true;
	}
	const isEqual = (a, b) => {
		if (typeof a !== typeof b) {
			return false;
		}
		if (a === null || typeof a !== 'object') {
			return Object.is(a, b);
		}
		if (Array.isArray(a) !== Array.isArray(b)) {
			return false;
		}
		const keys = Object.keys(a);
		return keys.length === Object.keys(b).length && keys.every((k) => k in b && isEqual(a[k], b[k]));
	};
	try {
		return isEqual(value, JSON.parse(JSON.stringify(value)));
	} catch {
		return false;
	}
}

function leftOut(item) {
	// Options that JSON cannot record, and the file name "<text>" (code
	// passed on standard input), which the Linter's configuration does
	// not match, are left out.
	if (!survivesJSON(item.options) || !survivesJSON(item.settings) || item.filename === '<text>') {
		return true;
	}
	if (item.parser || item.languageOptions?.parser) {
		return true;
	}
	const settings = item.settings || {};
	if ('import/parsers' in settings) {
		return true;
	}
	const resolver = settings['import/resolver'];
	if (resolver === undefined) {
		return false;
	}
	const names = typeof resolver === 'string' ? [resolver] : Array.isArray(resolver) ? resolver : Object.keys(resolver);
	return names.some((n) => n !== 'node');
}

const checkoutFiles = path.join(checkoutDir, 'tests', 'files');
const copyFiles = path.join(testdataDir, 'tests', 'files');
// The tests name folders of the checkout in options (packageDir of
// no-extraneous-dependencies): a folder of tests/files is the copy's, and
// another path of the checkout is the same path under
// <testdata folder>/tests/plugin-package, which holds a copy of the
// plugin's package.json.
const pluginPackage = path.join(testdataDir, 'tests', 'plugin-package');
function localPaths(value) {
	if (value === undefined) {
		return undefined;
	}
	return JSON.parse(JSON.stringify(value, (key, v) => {
		if (typeof v !== 'string') {
			return v;
		}
		if (v.startsWith(checkoutFiles)) {
			return copyFiles + v.slice(checkoutFiles.length);
		}
		if (v === checkoutDir || v.startsWith(checkoutDir + path.sep)) {
			return pluginPackage + v.slice(checkoutDir.length);
		}
		return v;
	}));
}

// marked writes "<testdata>" in place of the absolute path of <testdata
// folder> in a case's code and messages (the upstream tests build import
// paths from the working directory), so that the recording does not depend
// on where the repository is; the Go tests replace it with the folder's
// path. No recorded location depends on the path's length.
function marked(text) {
	return typeof text === 'string' ? text.split(testdataDir).join('<testdata>') : text;
}

function markedFix(fix) {
	return fix && typeof fix.text === 'string' ? {...fix, text: marked(fix.text)} : fix;
}

function localFilename(filename) {
	if (!filename) {
		return path.join(copyFiles, 'foo.js');
	}
	if (filename.startsWith(checkoutFiles)) {
		return copyFiles + filename.slice(checkoutFiles.length);
	}
	return path.resolve(filename);
}

for (const arg of ruleNames) {
	runs = [];
	// "<rule>:<file>" records the cases of the rule that <file> exports
	// ({<rule>: {valid, invalid}}, with file names relative to tests/files) in
	// <testdata folder>/extra/<rule>.json.
	const [ruleName, casesFile] = arg.split(':');
	let outputDir = testdataDir;
	if (casesFile) {
		const tests = require(path.resolve(casesFile))[ruleName] || {};
		// An absolute file name stays outside the fixtures.
		const fileOf = (c) => (typeof c === 'string' ? undefined : c.filename) || 'foo.js';
		const withFile = (c) => ({...(typeof c === 'string' ? {code: c} : c), filename: path.isAbsolute(fileOf(c)) ? fileOf(c) : path.join(checkoutFiles, fileOf(c))});
		runs.push({valid: (tests.valid || []).map(withFile), invalid: (tests.invalid || []).map(withFile)});
		outputDir = path.join(testdataDir, 'extra');
		fs.mkdirSync(outputDir, {recursive: true});
	} else {
		require(path.join(checkoutDir, 'tests', 'src', 'rules', ruleName + '.js'));
	}
	const rule = plugin.rules[ruleName];
	const cases = [];
	let skipped = 0;
	for (const run of runs) {
		const all = [...run.valid.map(c => ({c, valid: true})), ...run.invalid.map(c => ({c, valid: false}))];
		for (const {c, valid} of all) {
			const item = typeof c === 'string' ? {code: c} : c;
			if (!casesFile && leftOut(item)) {
				skipped++;
				continue;
			}
			const filename = localFilename(item.filename);
			const options = localPaths(item.options || []);
			const settings = localPaths(item.settings);
			// No configuration matches a file outside the working
			// directory; such a file is linted with the root folder as
			// the working directory.
			const outside = path.relative(testdataDir, filename).startsWith('..');
			const linter = new Linter({cwd: outside ? path.parse(filename).root : testdataDir});
			let messages = [];
			let error;
			try {
				messages = linter.verify(item.code, {
					// ESLint lints a file whose extension no pattern names
					// (a .jsx file) only when a pattern with the extension
					// matches it.
					files: ['**/*', ...(path.extname(filename) ? ['**/*' + path.extname(filename)] : [])],
					plugins: {import: plugin},
					rules: {['import/' + ruleName]: ['error', ...options]},
					// An extra case with "espree: true" runs with ESLint's
					// default parser and sourceType "module", which ESLint
					// copies into the parser options of espree, unlike
					// code analyzer's Babel configuration: the rules that
					// check parserOptions.sourceType run for it.
					languageOptions: item.espree ? {
						ecmaVersion: 'latest',
						sourceType: 'module',
						parserOptions: {ecmaFeatures: {jsx: true}},
					} : {
						ecmaVersion: jsOptions.ecmaVersion,
						sourceType: 'module',
						parser: babelParser,
						parserOptions,
					},
					settings: settings || {},
					linterOptions: {reportUnusedDisableDirectives: 'off'},
				}, filename);
			} catch (e) {
				error = e.message.split('\n')[0];
			}
			cases.push({
				valid,
				code: marked(item.code),
				options: recordedSettings(options),
				...(item.espree ? {sourceType: 'module', jsx: true} : {parser: 'babel'}),
				// A file outside testdata keeps its absolute name, so that the
				// cases do not depend on where the repository is.
				filename: outside ? filename : path.relative(testdataDir, filename),
				settings: recordedSettings(settings),
				error: marked(error),
				messages: messages.map(m => ({
					ruleId: m.ruleId,
					fatal: Boolean(m.fatal),
					message: marked(m.message),
					line: m.line,
					column: m.column,
					endLine: m.endLine ?? null,
					endColumn: m.endColumn ?? null,
					fix: markedFix(describeFix(m.fix)),
					suggestions: (m.suggestions || []).map(s => ({desc: marked(s.desc), fix: markedFix(describeFix(s.fix))})),
				})),
			});
		}
	}
	fs.writeFileSync(path.join(outputDir, ruleName + '.json'), JSON.stringify({rule: 'import/' + ruleName, skipped, cases}, null, 1) + '\n');
	console.log(`${ruleName}: ${cases.length} cases, ${skipped} left out`);
}
