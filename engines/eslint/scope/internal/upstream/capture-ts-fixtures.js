#!/usr/bin/env node
// Analyzes the fixtures of @typescript-eslint/scope-manager
// (packages/scope-manager/tests/fixtures at tag v8.74.0 of
// https://github.com/typescript-eslint/typescript-eslint) with
// @typescript-eslint/parser 8.74.0 and writes, for each fixture, its path,
// source text, options and analysis (scope-dump.js) as a JSON line.
// TestTSScopeManagerFixtures runs the same analyses with AnalyzeTS and
// compares them.
//
// The "//// @name = value" header lines of a fixture set the options
// sourceType, jsxPragma and jsxFragmentName; sourceType defaults to
// "script". .tsx fixtures are parsed with JSX. The fixtures of
// global-resolution are also analyzed with each lib list of extraLibs
// (written comma-separated as the lib option).
//
// Usage:
//   ESLINT_ENGINE_NODE_MODULES=<node_modules folder> node capture-ts-fixtures.js <fixtures folder> > ../../testdata/ts_scope_manager_fixtures.jsonl

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const {dumpScopeManager} = require('./scope-dump.js');

const fixturesDir = path.resolve(process.argv[2] || '');
const nodeModules = process.env.ESLINT_ENGINE_NODE_MODULES;
if (!process.argv[2] || !nodeModules) {
	console.error('usage: ESLINT_ENGINE_NODE_MODULES=<node_modules folder> node capture-ts-fixtures.js <fixtures folder>');
	process.exit(2);
}
const parser = require(require.resolve('@typescript-eslint/parser', {paths: [nodeModules]}));
const {visitorKeys} = require(require.resolve('@typescript-eslint/visitor-keys', {
	paths: [path.dirname(require.resolve('@typescript-eslint/parser', {paths: [nodeModules]}))]
}));

function walk(dir, out) {
	for (const entry of fs.readdirSync(dir, {withFileTypes: true}).sort((a, b) => a.name.localeCompare(b.name))) {
		const p = path.join(dir, entry.name);
		if (entry.isDirectory()) {
			walk(p, out);
		} else if (/\.tsx?$/.test(entry.name)) {
			out.push(p);
		}
	}
	return out;
}

const extraLibs = [['es5'], ['es2015', 'dom'], ['lib'], ['es2022.full', 'dom.iterable']];

function emit(file, code, options) {
	const rel = path.relative(fixturesDir, file);
	const record = {file: rel, code, options};
	try {
		const parserOptions = {...options, ecmaFeatures: {jsx: file.endsWith('.tsx')}, range: true};
		if (options.lib) {
			parserOptions.lib = options.lib.split(',');
		}
		const result = parser.parseForESLint(code, parserOptions);
		record.dump = dumpScopeManager(result.scopeManager, result.ast, visitorKeys, null);
	} catch (e) {
		record.error = String(e.message);
	}
	process.stdout.write(JSON.stringify(record) + '\n');
}

for (const file of walk(fixturesDir, [])) {
	const code = fs.readFileSync(file, 'utf8');
	const options = {sourceType: 'script'};
	for (const m of code.matchAll(/^\/\/\/\/ @(\w+) = (.+)$/gm)) {
		options[m[1]] = m[2].trim().replace(/^'(.*)'$/, '$1');
	}
	emit(file, code, options);
	if (path.relative(fixturesDir, file).startsWith('global-resolution')) {
		for (const lib of extraLibs) {
			emit(file, code, {...options, lib: lib.join(',')});
		}
	}
}
