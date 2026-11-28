#!/usr/bin/env node
// Extracts the RuleTester cases of the rule tests of eslint-plugin-react
// (tests/lib/rules at tag v7.37.5), eslint-plugin-jsx-a11y
// (__tests__/src/rules at tag v6.10.2) and eslint-plugin-react-hooks
// (packages/eslint-plugin-react-hooks/__tests__ of facebook/react at tag
// eslint-plugin-react-hooks@7.1.1), and records what the installed plugins
// report for each case in ESLint 9.39.5 with the parsers and parser options
// that code analyzer's base configuration gives the files the React rules
// apply to, as the expected values of the Go rules' tests:
//
//   - "babel": @babel/eslint-parser with the options of .js and .jsx files
//     (language_options.json, with @babel/preset-react);
//   - "typescript": @typescript-eslint/parser with the options of .tsx
//     files without projectService (no React rule needs type information).
//
// Every case is recorded with both parsers, except cases for Flow (the
// "flow" feature of eslint-plugin-react's and jsx-a11y's test helpers, and
// the hermes-eslint runs of the React hooks tests), which no code analyzer
// parser reads, and cases that the tests run only with TypeScript parsers
// (the "ts" and "types" features, and the React hooks tests' TypeScript
// runs), which are recorded with "typescript" only. A case that the tests
// run with several parsers of one kind is recorded once.
//
// Usage:
//   node extract-react-rule-cases.js <node_modules folder> <plugin package> <rule prefix> <output folder> <test file>...
//
// <node_modules folder> is code analyzer's node_modules folder. <plugin
// package> is eslint-plugin-react, eslint-plugin-jsx-a11y or
// eslint-plugin-react-hooks, and <rule prefix> its prefix in code analyzer
// (react, jsx-a11y, react-hooks). The rule name of a test file is its base
// name without "-test" and ".js"; for the React hooks tests it is given as
// "<rule>=<test file>". A test file whose runs test a core rule with the
// plugin's rules turned on by directive comments (jsx-uses-vars) writes
// <rule>--<core rule>.json.
//
// Case files written for this port (testdata/cases/<rule>.js of a rule
// package: a RuleTester run of the installed rule, mostly of code on which
// the upstream rule throws) are recorded the same way; the packages keep
// their output as testdata/<rule>--upstream-errors.json or in
// testdata/extra/<rule>.json.
//
// Each output file holds the code, options, filename, settings and parser
// of every case, and the messages ESLint's Linter gives with the rule
// turned on and the plugin's other rules defined (so that directive
// comments can turn them on), or the first line of the error ESLint throws.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

process.env.CI = '1';

const [nodeModules, pluginPackage, rulePrefix, outputFolder, ...testArgs] = process.argv.slice(2);
if (!nodeModules || !pluginPackage || !rulePrefix || !outputFolder || testArgs.length === 0) {
	console.error('usage: node extract-react-rule-cases.js <node_modules folder> <plugin package> <rule prefix> <output folder> <test file>...');
	process.exit(2);
}

const resolveInstalled = (request) => require.resolve(request, {paths: [nodeModules]});
const eslintDir = path.dirname(resolveInstalled('eslint/package.json'));
const {Linter} = require(path.join(eslintDir, 'lib/api.js'));
const {builtinRules} = require(path.join(eslintDir, 'lib/unsupported-api.js'));
const babelParser = require(resolveInstalled('@babel/eslint-parser'));
const tsParser = require(resolveInstalled('@typescript-eslint/parser'));
const babelCore = require(resolveInstalled('@babel/core'));
const babelTypes = require(resolveInstalled('@babel/types'));
const pluginDir = path.dirname(resolveInstalled(pluginPackage + '/package.json'));
const pluginModule = require(pluginDir);
const plugin = pluginModule.rules ? pluginModule : pluginModule.default;

const languageOptions = JSON.parse(fs.readFileSync(path.join(__dirname, '../../language_options.json'), 'utf8'));
const jsOptions = languageOptions['.jsx'];
const engineDir = path.dirname(resolveInstalled('@salesforce/code-analyzer-eslint-engine/package.json'));
const babelParserOptions = {
	...jsOptions.parserOptions,
	sourceType: undefined,
	babelOptions: {
		...jsOptions.parserOptions.babelOptions,
		configFile: false,
		presets: [require.resolve('@babel/preset-react', {paths: [engineDir]})],
	},
};
const tsOptions = languageOptions['.tsx'];
const tsParserOptions = {...tsOptions.parserOptions, projectService: undefined};

// Markers for the parsers that test files name.
const BABEL = 'parser:babel';
const TYPESCRIPT = 'parser:typescript';
const FLOW = 'parser:flow';
const markerParsers = {
	babel: {meta: {name: BABEL}, parse() {}},
	typescript: {meta: {name: TYPESCRIPT}, parse() {}},
	flow: {meta: {name: FLOW}, parse() {}},
};

function parserKind(parser) {
	if (parser == null) {
		return null;
	}
	const name = typeof parser === 'string' ? parser : String(parser.meta?.name || '');
	if (name === BABEL || /babel/.test(name)) {
		return 'babel';
	}
	if (name === TYPESCRIPT || /typescript/.test(name)) {
		return 'typescript';
	}
	if (name === FLOW || /hermes|flow/.test(name)) {
		return 'flow';
	}
	return 'other';
}

// The parsers helper of eslint-plugin-react's and jsx-a11y's tests,
// which expands each case into one case per parser. This one keeps each
// case once with its features.
const parsersHelper = {
	BABEL_ESLINT: BABEL,
	'@BABEL_ESLINT': BABEL,
	TYPESCRIPT_ESLINT: TYPESCRIPT,
	'@TYPESCRIPT_ESLINT': TYPESCRIPT,
	disableNewTS: (x) => x,
	skipDueToMultiErrorSorting: false,
	babelParserOptions: (test) => test.parserOptions,
	all(tests) {
		return tests.map((test) => {
			if (typeof test === 'string') {
				test = {code: test};
			}
			const copy = {...test, __features: [].concat(test.features || [])};
			delete copy.features;
			return copy;
		});
	},
};

let runs = [];
class FakeRuleTester {
	constructor(config) {
		this.config = config || {};
		this.plugins = {};
		this[Symbol.for('react.RuleTester.RuleDefiner')] = {defineRule: (id, rule) => this.defineRule(id, rule)};
	}
	defineRule(id, rule) {
		this.plugins[id] = rule;
	}
	run(name, rule, tests) {
		runs.push({name, rule, config: this.config, valid: tests.valid || [], invalid: tests.invalid || []});
	}
	static only(item) {
		return item;
	}
}
FakeRuleTester.setDefaultConfig = () => {};
FakeRuleTester.describe = (name, fn) => fn();
FakeRuleTester.it = (name, fn) => fn();
globalThis.describe = (name, fn) => fn();
globalThis.it = (name, fn) => fn && fn();
globalThis.test = globalThis.it;

// jsx-a11y's tests are ES modules with Flow annotations. This Babel plugin
// removes the annotations and turns imports and exports into CommonJS.
function stripFlowAndModules() {
	const t = babelTypes;
	const interop = (expr) => t.callExpression(t.identifier('__interopDefault'), [expr]);
	return {
		visitor: {
			Flow(p) {
				if (p.isTypeCastExpression()) {
					p.replaceWith(p.node.expression);
					return;
				}
				p.remove();
			},
			ImportDeclaration(p) {
				if (p.node.importKind === 'type' || p.node.importKind === 'typeof') {
					p.remove();
					return;
				}
				const req = t.callExpression(t.identifier('require'), [t.stringLiteral(p.node.source.value)]);
				const tmp = p.scope.generateUidIdentifier('m');
				const decls = [t.variableDeclarator(tmp, req)];
				for (const s of p.node.specifiers) {
					if (s.importKind === 'type' || s.importKind === 'typeof') {
						continue;
					}
					if (s.type === 'ImportDefaultSpecifier') {
						decls.push(t.variableDeclarator(s.local, interop(tmp)));
					} else if (s.type === 'ImportNamespaceSpecifier') {
						decls.push(t.variableDeclarator(s.local, tmp));
					} else {
						const imported = s.imported.type === 'Identifier' ? s.imported.name : s.imported.value;
						decls.push(t.variableDeclarator(s.local, t.memberExpression(tmp, t.stringLiteral(imported), true)));
					}
				}
				p.replaceWith(t.variableDeclaration('var', decls));
			},
			ExportDefaultDeclaration(p) {
				const decl = p.node.declaration;
				const target = t.memberExpression(t.identifier('exports'), t.identifier('default'));
				if ((decl.type === 'FunctionDeclaration' || decl.type === 'ClassDeclaration') && decl.id) {
					p.replaceWithMultiple([decl, t.expressionStatement(t.assignmentExpression('=', target, decl.id))]);
				} else {
					const expr = decl.type === 'FunctionDeclaration' ? t.functionExpression(null, decl.params, decl.body, decl.generator, decl.async) : decl;
					p.replaceWith(t.expressionStatement(t.assignmentExpression('=', target, expr)));
				}
			},
			ExportNamedDeclaration(p) {
				const decl = p.node.declaration;
				if (!decl) {
					p.remove();
					return;
				}
				const names = Object.keys(t.getBindingIdentifiers(decl, false, true));
				p.replaceWithMultiple([decl, ...names.map((n) => t.expressionStatement(t.assignmentExpression('=', t.memberExpression(t.identifier('exports'), t.identifier(n)), t.identifier(n))))]);
			},
		},
	};
}

const interopPrelude = 'var __interopDefault = (m) => (m && m.__esModule ? m.default : m); Object.defineProperty(exports, \'__esModule\', {value: true});\n';
const transformedCache = new Map();
function loadTransformed(file) {
	if (transformedCache.has(file)) {
		return transformedCache.get(file).exports;
	}
	const source = fs.readFileSync(file, 'utf8');
	const out = babelCore.transformSync(source, {
		filename: file,
		babelrc: false,
		configFile: false,
		parserOpts: {plugins: ['flow', 'jsx', 'objectRestSpread']},
		plugins: [stripFlowAndModules],
		sourceType: 'module',
	});
	const m = new Module(file, module);
	m.filename = file;
	m.paths = Module._nodeModulePaths(path.dirname(file));
	transformedCache.set(file, m);
	m._compile(interopPrelude + out.code, file);
	return m.exports;
}

const shims = {
	'object.entries': Object.entries,
	'object.fromentries': Object.fromEntries,
	'object.assign': Object.assign,
	'array.prototype.flatmap': (arr, fn) => arr.flatMap(fn),
	'array.prototype.flat': (arr, d) => arr.flat(d),
	'array-includes': (arr, v) => arr.includes(v),
	'object.values': Object.values,
	'string.prototype.matchall': (s, re) => s.matchAll(re),
	'axe-core': {utils: {getCheckMessage: () => ''}},
	tape: () => {},
	// The versions eslint-plugin-react 7.37.5's development dependencies
	// install, which some tests select cases by.
	'babel-eslint/package.json': {version: '10.1.0'},
	'@typescript-eslint/parser/package.json': {version: '8.17.0'},
	'hermes-eslint': markerParsers.flow,
	'babel-eslint': markerParsers.babel,
	'@babel/eslint-parser': markerParsers.babel,
	'typescript-eslint-parser': markerParsers.typescript,
	'@typescript-eslint/parser': markerParsers.typescript,
	'@typescript-eslint/parser-v2': markerParsers.typescript,
	'@typescript-eslint/parser-v3': markerParsers.typescript,
	'@typescript-eslint/parser-v4': markerParsers.typescript,
	'@typescript-eslint/parser-v5': markerParsers.typescript,
};

const fakeEslint = () => ({...require(path.join(eslintDir, 'lib/api.js')), RuleTester: FakeRuleTester});

const realLoad = Module._load;
const realResolve = Module._resolveFilename;
Module._resolveFilename = function (request, parent, ...rest) {
	if (request in shims || /^(babel-eslint|@babel\/eslint-parser|typescript-eslint-parser|@typescript-eslint\/parser(-v\d)?|hermes-eslint)$/.test(request)) {
		return request;
	}
	try {
		return realResolve.call(this, request, parent, ...rest);
	} catch (e) {
		if (request.startsWith('.') || path.isAbsolute(request)) {
			throw e;
		}
		return realResolve.call(this, request, parent, {paths: [nodeModules]});
	}
};
Module._load = function (request, parent, isMain) {
	if (request in shims) {
		return shims[request];
	}
	if (request === 'eslint' || request === 'eslint-v7' || request === 'eslint-v9') {
		return fakeEslint();
	}
	if (request === 'eslint/package.json' || request === 'eslint-v9/package.json') {
		return require(path.join(eslintDir, 'package.json'));
	}
	if (request === 'eslint/use-at-your-own-risk') {
		return require(path.join(eslintDir, 'lib/unsupported-api.js'));
	}
	if (request === pluginPackage) {
		// The React hooks tests read the rules from the default export.
		return {...pluginModule, default: plugin};
	}
	const parentFile = parent && parent.filename ? parent.filename : '';
	if (request.startsWith('.') && parentFile && !parentFile.startsWith(path.resolve(nodeModules))) {
		const target = path.resolve(path.dirname(parentFile), request);
		if (/helpers[/\\]parsers$/.test(target.replace(/\.js$/, ''))) {
			return parsersHelper;
		}
		if (/helpers[/\\]ruleTester$/.test(target.replace(/\.js$/, ''))) {
			return FakeRuleTester;
		}
		if (/helpers[/\\]getRuleDefiner$/.test(target.replace(/\.js$/, ''))) {
			return (tester) => tester[Symbol.for('react.RuleTester.RuleDefiner')];
		}
		if (/helpers[/\\]getESLintCoreRule$/.test(target.replace(/\.js$/, ''))) {
			return (id) => builtinRules.get(id);
		}
		// The plugin's sources: the installed, built package.
		const m = target.match(/[/\\](?:src|lib)[/\\](rules|util)[/\\](.+?)(\.js)?$/);
		if (m && !target.includes('__tests__') && !target.includes(path.sep + 'tests' + path.sep)) {
			return require(path.join(pluginDir, 'lib', m[1], m[2]));
		}
		if (/[/\\]src[/\\]index$/.test(target.replace(/\.js$/, '')) || /[/\\]lib[/\\]index$/.test(target.replace(/\.js$/, ''))) {
			return pluginModule;
		}
		if (target.includes('__tests__') && pluginPackage === 'eslint-plugin-jsx-a11y') {
			return loadTransformed(target.endsWith('.js') ? target : target + '.js');
		}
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

// ruleIdOf returns the ID of a rule object: a rule of the plugin or a core
// rule.
function ruleIdOf(rule, runName) {
	for (const [name, r] of Object.entries(plugin.rules)) {
		if (r === rule) {
			return rulePrefix + '/' + name;
		}
	}
	for (const [name, r] of builtinRules) {
		if (r === rule) {
			return name;
		}
	}
	throw new Error(`unknown rule of run ${runName}`);
}

// kindsOf returns the parsers a case is recorded with.
function kindsOf(run, item) {
	const explicit = parserKind(item.parser) || parserKind(item.languageOptions?.parser);
	const runParser = parserKind(run.config.parser) || parserKind(run.config.languageOptions?.parser);
	const features = new Set(item.__features || []);
	if (explicit) {
		return explicit === 'babel' || explicit === 'typescript' ? [explicit] : [];
	}
	if (features.has('flow')) {
		return [];
	}
	if (features.has('ts') || features.has('types')) {
		return ['typescript'];
	}
	if (runParser) {
		return runParser === 'babel' || runParser === 'typescript' ? [runParser] : [];
	}
	return ['babel', 'typescript'];
}

function lint(kind, ruleId, rule, item, run) {
	const linter = new Linter({cwd: process.cwd()});
	const ruleConfig = ['error', ...(item.options || [])];
	const plugins = {[rulePrefix]: {rules: plugin.rules}};
	for (const [id, r] of Object.entries(run.plugins || {})) {
		const [p, n] = id.split('/');
		plugins[p] = plugins[p] || {rules: {}};
		plugins[p].rules = {...plugins[p].rules, [n]: r};
	}
	const filename = item.filename || (kind === 'typescript' ? 'test.tsx' : 'test.js');
	const settings = {...(run.config.settings || {}), ...(item.settings || {})};
	const globals = {...(run.config.languageOptions?.globals || {}), ...(run.config.globals || {}), ...(item.languageOptions?.globals || {}), ...(item.globals || {})};
	const config = {
		files: ['**/*', '**/*.*'],
		plugins,
		rules: {[ruleId]: ruleConfig},
		languageOptions: kind === 'typescript'
			? {ecmaVersion: tsOptions.ecmaVersion, sourceType: 'module', parser: tsParser, parserOptions: tsParserOptions, globals}
			: {ecmaVersion: jsOptions.ecmaVersion, sourceType: 'module', parser: babelParser, parserOptions: babelParserOptions, globals},
		settings,
		linterOptions: {reportUnusedDisableDirectives: 'off'},
	};
	let messages = [];
	let error;
	try {
		messages = linter.verify(item.code, config, filename);
	} catch (e) {
		error = e.message.split('\n')[0];
	}
	return {
		valid: undefined,
		name: item.name,
		code: item.code,
		options: item.options || [],
		parser: kind,
		filename: item.filename,
		settings: Object.keys(settings).length ? settings : undefined,
		globals: Object.entries(globals).map(([name, value]) => ({name, value: String(value)})),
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
	};
}

function recordFile(ruleName, fileRuns) {
	const byRule = new Map();
	for (const run of fileRuns) {
		const ruleId = ruleIdOf(run.rule, run.name);
		if (!byRule.has(ruleId)) {
			byRule.set(ruleId, {cases: [], seen: new Set(), recorded: new Set(), skipped: new Set()});
		}
		const entry = byRule.get(ruleId);
		const all = [...run.valid.map(c => ({c, valid: true})), ...run.invalid.map(c => ({c, valid: false}))];
		for (const {c, valid} of all) {
			const item = typeof c === 'string' ? {code: c} : c;
			const kinds = kindsOf(run, item);
			const caseKey = item.code + '\0' + JSON.stringify(item.options || []);
			if (kinds.length === 0) {
				entry.skipped.add(caseKey);
				continue;
			}
			entry.recorded.add(caseKey);
			for (const kind of kinds) {
				const key = [kind, item.code, JSON.stringify(item.options || []), item.filename || '', JSON.stringify(item.settings || {})].join('\0');
				if (entry.seen.has(key)) {
					continue;
				}
				entry.seen.add(key);
				const recorded = lint(kind, ruleId, run.rule, item, run);
				recorded.valid = valid;
				entry.cases.push(recorded);
			}
		}
	}
	const primary = rulePrefix + '/' + ruleName;
	for (const [ruleId, entry] of byRule) {
		const base = ruleId === primary ? ruleName : ruleName + '--' + ruleId.replace(/\//g, '-');
		const file = path.join(outputFolder, base + '.json');
		// Cases left out: those that the tests run only with a Flow parser.
		const skipped = [...entry.skipped].filter((k) => !entry.recorded.has(k)).length;
		fs.writeFileSync(file, JSON.stringify({rule: ruleId, skipped, cases: entry.cases}, null, 1) + '\n');
		console.log(`${base}: ${entry.cases.length} cases, ${skipped} Flow cases left out`);
	}
}

fs.mkdirSync(outputFolder, {recursive: true});
for (const arg of testArgs) {
	let ruleName;
	let testFile = arg;
	const eq = arg.indexOf('=');
	if (eq > 0) {
		ruleName = arg.slice(0, eq);
		testFile = arg.slice(eq + 1);
	} else {
		ruleName = path.basename(testFile, '.js').replace(/-test$/, '');
	}
	runs = [];
	const resolved = path.resolve(testFile);
	if (pluginPackage === 'eslint-plugin-jsx-a11y') {
		loadTransformed(resolved);
	} else {
		require(resolved);
	}
	recordFile(ruleName, runs);
}
