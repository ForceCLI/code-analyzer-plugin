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
	run(name, rule, tests) {
		runs.push({valid: tests.valid || [], invalid: tests.invalid || []});
	}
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

// The mocha functions the tests call.
globalThis.context = globalThis.describe = globalThis.it = (name, fn) => fn();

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
	'array.prototype.flatmap': (array, fn) => array.flatMap(fn),
};
const realLoad = Module._load;
Module._load = function (request, parent, isMain) {
	if (Object.hasOwn(stubs, request)) {
		return stubs[request];
	}
	if (request === '../rule-tester') {
		return {RuleTester: FakeRuleTester, usingFlatConfig: true, withoutAutofixOutput: (t) => t};
	}
	if (request.startsWith('rules/')) {
		return {};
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
// settings (the tests build some paths from process.cwd()) as
// "<testdata>", which the Go tests replace with the folder's path.
function recordedSettings(settings) {
	if (settings === undefined) {
		return undefined;
	}
	return JSON.parse(JSON.stringify(settings, (key, value) => (typeof value === 'string' && value.startsWith(testdataDir) ? '<testdata>' + value.slice(testdataDir.length) : value)));
}

function leftOut(item) {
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
		const withFile = (c) => ({...(typeof c === 'string' ? {code: c} : c), filename: path.join(checkoutFiles, (typeof c === 'string' ? undefined : c.filename) || 'foo.js')});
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
			const linter = new Linter({cwd: testdataDir});
			let messages = [];
			let error;
			try {
				messages = linter.verify(item.code, {
					files: ['**/*'],
					plugins: {import: plugin},
					rules: {['import/' + ruleName]: ['error', ...(item.options || [])]},
					languageOptions: {
						ecmaVersion: jsOptions.ecmaVersion,
						sourceType: 'module',
						parser: babelParser,
						parserOptions,
					},
					settings: item.settings || {},
					linterOptions: {reportUnusedDisableDirectives: 'off'},
				}, filename);
			} catch (e) {
				error = e.message.split('\n')[0];
			}
			cases.push({
				valid,
				code: item.code,
				options: item.options || [],
				parser: 'babel',
				filename: path.relative(testdataDir, filename),
				settings: recordedSettings(item.settings),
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
	fs.writeFileSync(path.join(outputDir, ruleName + '.json'), JSON.stringify({rule: 'import/' + ruleName, skipped, cases}, null, 1) + '\n');
	console.log(`${ruleName}: ${cases.length} cases, ${skipped} left out`);
}
