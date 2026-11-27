#!/usr/bin/env node
// Extracts the cases of ESLint's tests of apply-disable-directives.js
// (tests/lib/linter/apply-disable-directives.js at tag v9.39.5) by running
// the test file with the installed ESLint 9.39.5 and recording the input
// and the result of every call of applyDisableDirectives.
//
// Usage:
//   node extract-disable-directive-cases.js <eslint source checkout> <node_modules folder> [output file]
// The output defaults to ../testdata/disable_directive_cases.json.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

const [eslintSource, nodeModules, outputArg] = process.argv.slice(2);
if (!eslintSource || !nodeModules) {
	console.error('usage: node extract-disable-directive-cases.js <eslint source checkout> <node_modules folder> [output file]');
	process.exit(2);
}
const outputFile = path.resolve(outputArg || path.join(__dirname, '..', 'testdata', 'disable_directive_cases.json'));
const eslintDir = path.dirname(require.resolve('eslint/package.json', {paths: [nodeModules]}));
const apply = require(path.join(eslintDir, 'lib/linter/apply-disable-directives.js'));
const jslang = require(path.join(eslintDir, 'lib/languages/js/index.js'));

const cases = [];
const testNames = [];

function record(options) {
	const parents = [];
	const parentIndex = p => {
		if (!p) {
			return null;
		}
		let i = parents.indexOf(p);
		if (i < 0) {
			i = parents.push(p) - 1;
		}
		return i;
	};
	const input = {
		directives: options.directives.map(d => ({
			parent: parentIndex(d.parentDirective),
			type: d.type,
			line: d.line,
			column: d.column,
			ruleId: d.ruleId,
			justification: d.justification ?? '',
		})),
		problems: JSON.parse(JSON.stringify(options.problems)),
		reportUnusedDisableDirectives: options.reportUnusedDisableDirectives ?? 'off',
		disableFixes: Boolean(options.disableFixes),
		sourceText: options.sourceCode && typeof options.sourceCode.text === 'string' ? options.sourceCode.text : null,
	};
	input.parents = parents.map(p => ({range: p.node.range, loc: p.node.loc, value: p.value, ruleIds: p.ruleIds}));
	let result, error;
	try {
		result = apply(options);
	} catch (e) {
		error = e.message;
	}
	cases.push({test: testNames.join(' '), input, result: result === undefined ? null : JSON.parse(JSON.stringify(result)), error: error ?? null});
	if (error) {
		throw new Error(error);
	}
	return result;
}

const realLoad = Module._load;
Module._load = function (request, parent, isMain) {
	if (request === 'chai') {
		return {assert: new Proxy({}, {get: () => () => {}})};
	}
	if (request.endsWith('/lib/linter/apply-disable-directives')) {
		return record;
	}
	if (request.endsWith('/lib/languages/js')) {
		return jslang;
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
	try {
		fn();
	} catch {
		// The recorded case holds the error.
	}
	testNames.pop();
};

require(path.join(eslintSource, 'tests/lib/linter/apply-disable-directives.js'));
fs.writeFileSync(outputFile, JSON.stringify(cases, null, 1) + '\n');
console.log(`${cases.length} cases written to ${outputFile}`);
