#!/usr/bin/env node
// Runs the tests of eslint-scope 8.4.0 (the tests folder of
// packages/eslint-scope at tag eslint-scope-v8.4.0 of
// https://github.com/eslint/js) with eslint-scope 8.4.0 from ESLint
// 9.39.5's node_modules, and writes every analyze call they make as a JSON
// line: the test title, the source text, the espree options, the
// eslint-scope options and the analysis (scope-dump.js). TestESLintScopeTests
// runs the same analyses with the scope package and compares them.
//
// Usage:
//   node capture-eslint-scope-tests.mjs <tests folder> > ../../testdata/eslint_scope_tests.jsonl
// with ESLINT_ENGINE_NODE_MODULES set to the node_modules folder of
// @salesforce/plugin-code-analyzer 5.16.0.
//
// The tests' assertions run against eslint-scope itself; chai's expect is
// replaced by a stub that only runs the functions passed to
// expect(...).to.throw. Analyses of trees that a test changed after
// parsing, or that do not come from espree.parse, are written with a skip
// reason. typescript.js is not run (it needs @typescript-eslint/parser).

import {createRequire, register} from 'node:module';
import fs from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';

const testsDir = path.resolve(process.argv[2] || '');
const nodeModules = process.env.ESLINT_ENGINE_NODE_MODULES;
if (!process.argv[2] || !nodeModules) {
	console.error('usage: ESLINT_ENGINE_NODE_MODULES=<node_modules folder> node capture-eslint-scope-tests.mjs <tests folder>');
	process.exit(2);
}

const require = createRequire(import.meta.url);
const resolveFrom = (id, dir) => require.resolve(id, {paths: [dir]});
const eslintDir = path.dirname(resolveFrom('eslint/package.json', nodeModules));
const scopeDir = path.dirname(resolveFrom('eslint-scope/package.json', eslintDir));
const espreePath = resolveFrom('espree', eslintDir);
const evkPath = resolveFrom('eslint-visitor-keys', path.join(eslintDir, 'lib'));
const esrecursePath = resolveFrom('esrecurse', scopeDir);
const {dumpScopeManager} = require('./scope-dump.js');
const realEspree = require(espreePath);
const evk = require(evkPath);

const espreeWrapper = `
import real from ${JSON.stringify(pathToFileURL(espreePath).href)};
export const {tokenize, version, VisitorKeys, Syntax, latestEcmaVersion, supportedEcmaVersions} = real;
// Ranges identify nodes in the dumps; they do not change the analysis.
export function parse(code, options) {
	const ast = real.parse(code, {...options, range: true});
	globalThis.__parsed.set(ast, {code, options});
	return ast;
}
export default {...real, parse};
`;
const scopeWrapper = `
import * as real from ${JSON.stringify(pathToFileURL(path.join(scopeDir, 'lib', 'index.js')).href)};
export * from ${JSON.stringify(pathToFileURL(path.join(scopeDir, 'lib', 'index.js')).href)};
export function analyze(ast, options) {
	return globalThis.__capture(ast, options, real.analyze);
}
export default {...real, analyze};
`;
const chaiStub = `
function stub(target) {
	const handler = {
		get(_, prop) {
			if (prop === 'throw' || prop === 'throws') {
				return () => {
					try {
						target();
					} catch {
						// The test expects the error.
					}
					return proxy;
				};
			}
			return proxy;
		},
		apply() {
			return proxy;
		}
	};
	const proxy = new Proxy(function () {}, handler);
	return proxy;
}
export function expect(target) {
	return stub(typeof target === 'function' ? target : () => {});
}
export default {expect};
`;

const mapping = {
	espree: 'data:text/javascript,' + encodeURIComponent(espreeWrapper),
	chai: 'data:text/javascript,' + encodeURIComponent(chaiStub),
	'eslint-visitor-keys': pathToFileURL(evkPath).href,
	esrecurse: pathToFileURL(esrecursePath).href,
	'../lib/index.js': 'data:text/javascript,' + encodeURIComponent(scopeWrapper)
};
register('data:text/javascript,' + encodeURIComponent(`
const mapping = ${JSON.stringify(mapping)};
export async function resolve(specifier, context, next) {
	if (Object.hasOwn(mapping, specifier)) {
		return {url: mapping[specifier], shortCircuit: true};
	}
	return next(specifier, context);
}
`));

globalThis.__parsed = new WeakMap();
const seen = new Set();
let currentTitle = '';
let currentFile = '';

function serializeOptions(options) {
	const out = {};
	for (const [k, v] of Object.entries(options || {})) {
		if (k === 'childVisitorKeys') {
			out[k] = v === evk.KEYS ? 'KEYS' : v;
		} else if (k === 'fallback') {
			out[k] = typeof v === 'function' ? (v === evk.getKeys ? 'getKeys' : 'function') : v;
		} else {
			out[k] = v;
		}
	}
	return out;
}

globalThis.__capture = (ast, options, analyze) => {
	const info = globalThis.__parsed.get(ast);
	const record = {file: currentFile, title: currentTitle};
	let manager;
	try {
		manager = analyze(ast, options);
	} catch (e) {
		if (info) {
			record.code = info.code;
			record.parse = info.options || {};
			record.options = serializeOptions(options);
			record.error = String(e.message);
			emit(record);
		}
		throw e;
	}
	if (!info) {
		record.skip = 'the tree does not come from espree.parse';
		emit(record);
		return manager;
	}
	record.code = info.code;
	record.parse = info.options || {};
	record.options = serializeOptions(options);
	if (JSON.stringify(ast) !== JSON.stringify(realEspree.parse(info.code, {...info.options, range: true}))) {
		record.skip = 'the test changed the tree after parsing';
		emit(record);
		return manager;
	}
	record.dump = dumpScopeManager(manager, ast, evk.KEYS, null);
	emit(record);
	return manager;
};

function emit(record) {
	const key = JSON.stringify([record.code, record.parse, record.options, record.skip || '']);
	if (seen.has(key)) {
		return;
	}
	seen.add(key);
	process.stdout.write(JSON.stringify(record) + '\n');
}

// A minimal mocha: suites with beforeEach hooks and tests.
function newSuite(title, parent) {
	return {title, parent, hooks: [], tests: [], suites: []};
}
const root = newSuite('', null);
let suite = root;
globalThis.describe = (title, fn) => {
	const s = newSuite(title, suite);
	suite.suites.push(s);
	const previous = suite;
	suite = s;
	fn();
	suite = previous;
};
globalThis.describe.skip = () => {};
globalThis.describe.only = globalThis.describe;
globalThis.it = (title, fn) => {
	suite.tests.push({title, fn});
};
globalThis.it.skip = () => {};
globalThis.it.only = globalThis.it;
globalThis.beforeEach = fn => {
	suite.hooks.push(fn);
};
globalThis.before = globalThis.beforeEach;
globalThis.afterEach = () => {};
globalThis.after = () => {};

function titleOf(s, testTitle) {
	const parts = [];
	for (let x = s; x && x.parent; x = x.parent) {
		parts.unshift(x.title);
	}
	parts.push(testTitle);
	return parts.join(' > ');
}

async function run(s) {
	for (const t of s.tests) {
		currentTitle = titleOf(s, t.title);
		const chain = [];
		for (let x = s; x; x = x.parent) {
			chain.unshift(x);
		}
		try {
			for (const x of chain) {
				for (const h of x.hooks) {
					await h();
				}
			}
			await t.fn();
		} catch (e) {
			console.error(`${currentFile}: ${currentTitle}: ${e.stack}`);
		}
	}
	for (const child of s.suites) {
		await run(child);
	}
}

const files = fs.readdirSync(testsDir).filter(f => f.endsWith('.js') && f !== 'typescript.js').sort();
for (const f of files) {
	root.suites = [];
	root.tests = [];
	await import(pathToFileURL(path.join(testsDir, f)).href);
	currentFile = f;
	await run(root);
}
