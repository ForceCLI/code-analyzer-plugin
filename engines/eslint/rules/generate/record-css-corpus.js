#!/usr/bin/env node
// Records what the rules of @eslint/css 0.9.0 report for CSS files, for
// the corpus comparison of rules/css (corpus_test.go, run with
// CSS_CORPUS_RESULTS=<output file>): one JSON line {file, rule, options,
// error, messages} per file and rule, each with only that rule turned on,
// with code analyzer's CSS language options ("css/css" with
// {tolerant: true}).
//
// Usage:
//   node record-css-corpus.js <node_modules folder> <file list> <output file> [<options JSON>]
//
// <node_modules folder> is code analyzer's node_modules folder. <file
// list> holds one path of a CSS file per line. <options JSON> maps rule
// names (without "css/") to their options.

'use strict';

const fs = require('node:fs');
const path = require('node:path');

const [nodeModules, list, out, optionsJSON] = process.argv.slice(2);
if (!nodeModules || !list || !out) {
	console.error('usage: node record-css-corpus.js <node_modules folder> <file list> <output file> [<options JSON>]');
	process.exit(2);
}
const resolveInstalled = (request) => require.resolve(request, {paths: [nodeModules]});
const {Linter} = require(path.join(path.dirname(resolveInstalled('eslint/package.json')), 'lib/api.js'));
const css = require(resolveInstalled('@eslint/css'));
const plugin = css.default || css;
const ruleOptions = optionsJSON ? JSON.parse(optionsJSON) : {};
const files = fs.readFileSync(list, 'utf8').split('\n').filter(Boolean);
const fd = fs.openSync(out, 'w');
for (const file of files) {
	const code = fs.readFileSync(file, 'utf8');
	for (const rule of Object.keys(plugin.rules)) {
		const linter = new Linter();
		let messages, error;
		try {
			messages = linter.verify(code, {
				files: ['**/*.css'],
				plugins: {css: plugin},
				language: 'css/css',
				languageOptions: {tolerant: true},
				rules: {['css/' + rule]: ['error', ...(ruleOptions[rule] || [])]},
				linterOptions: {reportUnusedDisableDirectives: 'off'},
			}, 'test.css');
		} catch (e) {
			error = e.message.split('\n')[0];
		}
		fs.writeSync(fd, JSON.stringify({
			file,
			rule: 'css/' + rule,
			options: ruleOptions[rule] || [],
			error,
			messages: (messages || []).map(m => ({
				ruleId: m.ruleId,
				fatal: Boolean(m.fatal),
				message: m.message,
				line: m.line,
				column: m.column,
				endLine: m.endLine ?? null,
				endColumn: m.endColumn ?? null,
				fix: m.fix ? {range: m.fix.range, text: m.fix.text} : null,
				suggestions: [],
			})),
		}) + '\n');
	}
}
