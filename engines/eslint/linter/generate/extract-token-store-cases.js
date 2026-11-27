#!/usr/bin/env node
// Extracts the cases of ESLint's token store tests
// (tests/lib/languages/js/source-code/token-store.js at tag v9.39.5) by
// running the test file with the TokenStore of the installed ESLint 9.39.5
// and recording every call of a TokenStore method: the source text the
// store was made from, the method, its arguments and its result. The
// tests assert those results, so they are the expected values of the
// port's table test.
//
// Usage:
//   node extract-token-store-cases.js <eslint source checkout> <node_modules folder> [output file]
// The output defaults to ../testdata/token_store_cases.json.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

const [eslintSource, nodeModules, outputArg] = process.argv.slice(2);
if (!eslintSource || !nodeModules) {
	console.error('usage: node extract-token-store-cases.js <eslint source checkout> <node_modules folder> [output file]');
	process.exit(2);
}
const outputFile = path.resolve(outputArg || path.join(__dirname, '..', 'testdata', 'token_store_cases.json'));
const testFile = path.join(eslintSource, 'tests/lib/languages/js/source-code/token-store.js');
const eslintDir = path.dirname(require.resolve('eslint/package.json', {paths: [nodeModules]}));
const tokenStorePath = path.join(eslintDir, 'lib/languages/js/source-code/token-store/index.js');
const espree = require(require.resolve('espree', {paths: [nodeModules]}));
const TokenStore = require(tokenStorePath);

// The source text of each parsed program.
const sources = new Map();
const realParse = espree.parse;
espree.parse = function (code, options) {
	const ast = realParse.call(this, code, options);
	sources.set(ast.tokens, {code, ast});
	return ast;
};

const cases = [];
const testNames = [];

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
			if (key === 'parent' || key === 'tokens' || key === 'comments' || key === 'loc' || key === 'range') {
				continue;
			}
			const value = node[key];
			if (Array.isArray(value)) {
				for (let i = 0; i < value.length; i++) {
					const found = walk(value[i], p.concat([key, String(i)]));
					if (found) {
						return found;
					}
				}
			} else if (value && typeof value === 'object') {
				const found = walk(value, p.concat([key]));
				if (found) {
					return found;
				}
			}
		}
		return null;
	}
	return walk(root, []);
}

function describeArg(store, arg) {
	if (typeof arg === 'function') {
		return {filter: arg.toString()};
	}
	if (arg === undefined) {
		return {undefined: true};
	}
	if (arg === null || typeof arg !== 'object') {
		return {value: arg};
	}
	const {ast} = store.__source;
	const tokenIndex = ast.tokens.indexOf(arg);
	if (tokenIndex >= 0) {
		return {token: tokenIndex};
	}
	const commentIndex = ast.comments.indexOf(arg);
	if (commentIndex >= 0) {
		return {comment: commentIndex};
	}
	if (arg.type) {
		const p = nodePath(ast, arg);
		if (p) {
			return {node: p.join('.')};
		}
	}
	if (Array.isArray(arg.range) && !arg.type) {
		return {range: arg.range};
	}
	const options = {};
	for (const [k, v] of Object.entries(arg)) {
		options[k] = typeof v === 'function' ? {filter: v.toString()} : v;
	}
	return {options};
}

function describeResult(value) {
	if (value === null || value === undefined) {
		return null;
	}
	if (typeof value === 'boolean') {
		return value;
	}
	if (Array.isArray(value)) {
		return value.map(describeResult);
	}
	return {type: value.type, value: value.value, range: value.range};
}

class RecordingTokenStore extends TokenStore {
	constructor(tokens, comments) {
		super(tokens, comments);
		const source = sources.get(tokens);
		if (!source) {
			throw new Error('a token store of an unknown program');
		}
		this.__source = source;
		const methods = Object.getOwnPropertyNames(TokenStore.prototype).filter(m => m !== 'constructor');
		for (const method of methods) {
			const original = TokenStore.prototype[method];
			this[method] = (...args) => {
				const result = original.apply(this, args);
				cases.push({
					test: testNames.join(' '),
					code: source.code,
					method,
					args: args.map(a => describeArg(this, a)),
					result: describeResult(result),
				});
				return result;
			};
		}
	}
}

// Replace the module the test requires.
require.cache[tokenStorePath].exports = RecordingTokenStore;

const stubs = {
	chai: {assert: new Proxy({}, {get: () => () => {}})},
	espree,
};
const realLoad = Module._load;
Module._load = function (request, parent, isMain) {
	if (request in stubs) {
		return stubs[request];
	}
	if (request.endsWith('/lib/languages/js/source-code/token-store')) {
		return RecordingTokenStore;
	}
	return realLoad.call(this, request, parent, isMain);
};

global.describe = (name, fn) => {
	testNames.push(name);
	fn();
	testNames.pop();
};
global.it = (name, fn) => {
	testNames.push(name);
	fn();
	testNames.pop();
};

require(testFile);
fs.writeFileSync(outputFile, JSON.stringify(cases, null, 1) + '\n');
console.log(`${cases.length} cases written to ${outputFile}`);
