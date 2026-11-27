#!/usr/bin/env node
// Extracts cases of ESLint's SourceCode tests
// (tests/lib/languages/js/source-code/source-code.js at tag v9.39.5) by
// running the test file with the installed ESLint 9.39.5 and recording the
// calls of the SourceCode methods that the port provides: the text and
// source type of the file, the arguments (nodes by property path, tokens
// and comments by index) and the result or the error.
//
// Usage:
//   node extract-source-code-cases.js <eslint source checkout> <node_modules folder> [output file]
// The output defaults to ../testdata/source_code_cases.json.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

const [eslintSource, nodeModules, outputArg] = process.argv.slice(2);
if (!eslintSource || !nodeModules) {
	console.error('usage: node extract-source-code-cases.js <eslint source checkout> <node_modules folder> [output file]');
	process.exit(2);
}
const outputFile = path.resolve(outputArg || path.join(__dirname, '..', 'testdata', 'source_code_cases.json'));
const eslintDir = path.dirname(require.resolve('eslint/package.json', {paths: [nodeModules]}));
const SourceCode = require(path.join(eslintDir, 'lib/languages/js/source-code/source-code.js'));

const methods = [
	'getText', 'getLocFromIndex', 'getIndexFromLoc', 'isSpaceBetween', 'isSpaceBetweenTokens',
	'getCommentsBefore', 'getCommentsAfter', 'getCommentsInside', 'getJSDocComment', 'getNodeByRangeIndex',
	'getLines', 'getAllComments', 'getAncestors', 'getInlineConfigNodes', 'getDisableDirectives',
];
const cases = [];
const testNames = [];
let depth = 0;

function nodePath(root, target) {
	const seen = new Set();
	function walk(node, p) {
		if (node === target) {
			return p;
		}
		if (!node || typeof node !== 'object' || seen.has(node)) {
			return null;
		}
		seen.add(node);
		for (const key of Object.keys(node)) {
			if (['parent', 'tokens', 'comments', 'loc', 'range'].includes(key)) {
				continue;
			}
			const v = node[key];
			if (Array.isArray(v)) {
				for (let i = 0; i < v.length; i++) {
					const f = walk(v[i], p.concat([key, String(i)]));
					if (f) {
						return f;
					}
				}
			} else if (v && typeof v === 'object') {
				const f = walk(v, p.concat([key]));
				if (f) {
					return f;
				}
			}
		}
		return null;
	}
	const r = walk(root, []);
	return r && r.join('.');
}

function describe(sc, v) {
	if (v === undefined) {
		return {undefined: true};
	}
	if (v === null || typeof v !== 'object') {
		return {value: v};
	}
	if (Array.isArray(v)) {
		return {list: v.map(x => describe(sc, x))};
	}
	const t = sc.ast.tokens.indexOf(v);
	if (t >= 0) {
		return {token: t, tokenValue: v.value};
	}
	const c = sc.ast.comments.indexOf(v);
	if (c >= 0) {
		return {comment: c, tokenValue: v.value};
	}
	if (typeof v.type === 'string' && v.range) {
		const p = nodePath(sc.ast, v);
		if (p !== null) {
			return {node: p};
		}
		return {range: v.range};
	}
	if (v instanceof Error) {
		return {error: v.message};
	}
	return {object: JSON.parse(JSON.stringify(v, (k, x) => (k === 'node' && x && x.range) ? {range: x.range} : x))};
}

for (const method of methods) {
	const original = SourceCode.prototype[method];
	SourceCode.prototype[method] = function (...args) {
		depth++;
		let result, error;
		try {
			result = original.apply(this, args);
		} catch (e) {
			error = e.message;
		}
		depth--;
		if (depth === 0) {
			const jsx = this.ast.tokens.some(t => t.type.startsWith('JSX'));
			cases.push({
				test: testNames.join(' '),
				code: this.text,
				hasBOM: this.hasBOM,
				sourceType: this.ast.sourceType,
				jsx,
				method,
				args: args.map(a => describe(this, a)),
				result: error === undefined ? describe(this, result) : null,
				error: error ?? null,
			});
		}
		if (error !== undefined) {
			throw new Error(error);
		}
		return result;
	};
}

const realLoad = Module._load;
Module._load = function (request, parent, isMain) {
	if (request === 'chai') {
		return {assert: new Proxy(() => {}, {get: () => () => {}, apply: () => {}})};
	}
	if (request.startsWith('.') && parent && parent.filename) {
		const resolved = path.resolve(path.dirname(parent.filename), request);
		const sourceLib = path.join(eslintSource, 'lib') + path.sep;
		if (resolved.startsWith(sourceLib)) {
			return realLoad.call(this, path.join(eslintDir, 'lib', resolved.slice(sourceLib.length)), parent, isMain);
		}
	}
	if (!request.startsWith('.') && !request.startsWith('node:') && !path.isAbsolute(request)) {
		try {
			return realLoad.call(this, request, parent, isMain);
		} catch {
			try {
				return realLoad.call(this, require.resolve(request, {paths: [nodeModules]}), parent, isMain);
			} catch {
				// sinon and other test helpers: a stand-in that does nothing.
				const stub = new Proxy(function () {}, {get: (t, k) => (k === 'then' ? undefined : stub), apply: () => stub, construct: () => stub});
				return stub;
			}
		}
	}
	return realLoad.call(this, request, parent, isMain);
};

// Stand-ins for mocha: suites run at once, and the before and beforeEach
// hooks of the enclosing suites run before each test.
const frames = [];
global.describe = (name, fn) => {
	testNames.push(name);
	frames.push({before: [], beforeEach: [], beforeDone: false});
	try {
		fn();
	} catch {
		// Suites that need what the stand-ins do not provide are left out.
	}
	frames.pop();
	testNames.pop();
};
global.describe.skip = () => {};
global.it = (name, fn) => {
	testNames.push(name);
	try {
		for (const frame of frames) {
			if (!frame.beforeDone) {
				frame.beforeDone = true;
				frame.before.forEach(h => h());
			}
			frame.beforeEach.forEach(h => h());
		}
		fn();
	} catch {
		// The recorded cases hold the results.
	}
	testNames.pop();
};
global.it.skip = () => {};
global.beforeEach = h => frames.at(-1).beforeEach.push(h);
global.before = h => frames.at(-1).before.push(h);
global.afterEach = () => {};
global.after = () => {};

require(path.join(eslintSource, 'tests/lib/languages/js/source-code/source-code.js'));
fs.writeFileSync(outputFile, JSON.stringify(cases, null, 1) + '\n');
console.log(`${cases.length} cases written to ${outputFile}`);
