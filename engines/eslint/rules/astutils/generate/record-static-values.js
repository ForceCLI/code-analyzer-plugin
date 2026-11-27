#!/usr/bin/env node
// Records what @eslint-community/eslint-utils' getStaticValue and
// getStringIfConstant return for the expression of the last statement of
// each program in static-value-cases.txt (one program per line), with the
// program's scope, as testdata/static_values.json.
//
// Usage: node record-static-values.js <node_modules folder>

'use strict';

const fs = require('node:fs');
const path = require('node:path');

const nodeModules = process.argv[2] || process.env.ESLINT_ENGINE_NODE_MODULES;
const {Linter} = require(require.resolve('eslint', {paths: [nodeModules]}));
const {getStaticValue, getStringIfConstant} = require(require.resolve('@eslint-community/eslint-utils', {paths: [nodeModules]}));

function serialize(v) {
	if (v === undefined) return 'undefined';
	if (v === null) return 'null';
	const t = typeof v;
	if (t === 'number') return Object.is(v, -0) ? 'number:-0' : 'number:' + String(v);
	if (t === 'string') return 'string:' + JSON.stringify(v);
	if (t === 'boolean' || t === 'bigint') return t + ':' + String(v);
	if (t === 'function') return 'function:' + v.name;
	if (Array.isArray(v)) return '[' + v.map(serialize).join(',') + ']';
	if (v instanceof RegExp) return 'regexp:' + String(v);
	if (Object.getPrototypeOf(v) === Object.prototype) {
		return '{' + Object.keys(v).map(k => JSON.stringify(k) + ':' + serialize(v[k])).join(',') + '}';
	}
	return 'object:' + Object.prototype.toString.call(v);
}

const casesFile = path.join(__dirname, 'static-value-cases.txt');
const programs = fs.readFileSync(casesFile, 'utf8').split('\n').filter(line => line.trim() !== '' && !line.startsWith('#'));
const results = [];
for (const code of programs) {
	let result;
	const linter = new Linter();
	const messages = linter.verify(code, {
		languageOptions: {ecmaVersion: 'latest', sourceType: 'module'},
		plugins: {test: {rules: {record: {create(context) {
			return {
				'Program:exit'(node) {
					const statement = node.body.at(-1);
					const scope = context.sourceCode.getScope(node);
					const value = getStaticValue(statement.expression, scope);
					const string = getStringIfConstant(statement.expression, scope);
					result = {
						code,
						static: value !== null,
						value: value === null ? '' : serialize(value.value),
						optional: Boolean(value && value.optional),
						string,
					};
				},
			};
		}}}}},
		rules: {'test/record': 'error'},
	});
	if (!result) {
		throw new Error(`${code}: ${JSON.stringify(messages)}`);
	}
	results.push(result);
}
fs.writeFileSync(path.join(__dirname, '..', 'testdata', 'static_values.json'), JSON.stringify(results, null, 1) + '\n');
console.log(`${results.length} programs`);
