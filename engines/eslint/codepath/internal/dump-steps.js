#!/usr/bin/env node
// Runs ESLint 9.39.5's SourceCode.traverse() (the node visits interleaved
// with the code path analysis events) on JavaScript and TypeScript files
// and writes the steps as JSON lines, one object per file:
//
//   {"file": "...", "parser": "...", "steps": ["..."]}   on success
//   {"file": "...", "error": "..."}            when the parser fails
//
// Each step is a string:
//   ">Type@start-end"                          enter a node
//   "<Type@start-end"                          leave a node
//   "onCodePathStart s1 Type@start-end"        a code path event, with the
//   "onCodePathSegmentStart s1_1 Type@..."     code path or segment IDs and
//   "onCodePathSegmentLoop s1_2 s1_3 Type@..." the node argument
//
// Ranges are in UTF-16 code units. JavaScript (.js, .jsx, .mjs, .cjs) is
// parsed with espree (latest ECMAScript, module, JSX for .jsx; commonjs for
// .cjs and for a /*languageOptions*/ comment as in ESLint's code path
// fixtures) and traversed
// with eslint-visitor-keys, as ESLint does without a custom parser.
// TypeScript (.ts, .tsx, .mts, .cts) is parsed with @typescript-eslint/parser
// and traversed with its visitor keys. codepath's parity test compares the
// output with codepath.Steps.
//
// With DUMP_STEPS_PARSER=typescript, JavaScript files are parsed with
// @typescript-eslint/parser too, which accepts the decorators of Lightning
// web components that espree rejects. Each record has a "parser" property
// that says which parser read the file.
//
// Usage:
//   node dump-steps.js <node_modules folder> <file list> <output file>
// The folder may also be given in ESLINT_ENGINE_NODE_MODULES; it is the
// node_modules folder of @salesforce/plugin-code-analyzer 5.16.0. The file
// list has one path per line; "-" reads it from standard input.

'use strict';

const fs = require('node:fs');
const path = require('node:path');

const args = process.argv.slice(2);
if (args.length === 2 && process.env.ESLINT_ENGINE_NODE_MODULES) {
	args.unshift(process.env.ESLINT_ENGINE_NODE_MODULES);
}
if (args.length !== 3) {
	console.error('usage: node dump-steps.js <node_modules folder> <file list> <output file>');
	process.exit(2);
}
const nodeModules = path.resolve(args[0]);
const fileList = args[1] === '-' ? fs.readFileSync(0, 'utf8') : fs.readFileSync(args[1], 'utf8');
const out = fs.openSync(args[2], 'w');

const eslintDir = path.join(nodeModules, 'eslint');
const fromEslint = (m) => require(require.resolve(m, {paths: [eslintDir]}));
const fromRoot = (m) => require(require.resolve(m, {paths: [nodeModules]}));

const SourceCode = require(path.join(eslintDir, 'lib', 'languages', 'js', 'source-code', 'source-code.js'));
const espree = fromEslint('espree');
const evk = fromEslint('eslint-visitor-keys');
const tsParser = fromRoot('@typescript-eslint/parser');

function nodeText(node) {
	return node ? `${node.type}@${node.range[0]}-${node.range[1]}` : 'null';
}

function stepText(step) {
	if (step.kind === 1) {
		return (step.phase === 1 ? '>' : '<') + nodeText(step.target);
	}
	const parts = [step.target];
	for (const arg of step.args) {
		if (arg && typeof arg === 'object' && 'type' in arg && Array.isArray(arg.range)) {
			parts.push(nodeText(arg));
		} else if (arg && typeof arg === 'object' && typeof arg.id === 'string') {
			parts.push(arg.id);
		} else {
			parts.push(String(arg));
		}
	}
	return parts.join(' ');
}

// sourceTypeOf returns "commonjs" for a .cjs file or a file with a
// /*languageOptions { "sourceType": "commonjs" } */ comment, as ESLint's
// code path fixtures have, and "module" otherwise.
function sourceTypeOf(ext, text) {
	const m = /\/\*languageOptions\s((?:.|[\r\n])+?)\*\//u.exec(text);
	if (m) {
		return JSON.parse(m[1]).sourceType || 'module';
	}
	return ext === '.cjs' ? 'commonjs' : 'module';
}

function parse(file, text) {
	const ext = path.extname(file).toLowerCase();
	if (['.ts', '.tsx', '.mts', '.cts'].includes(ext) || process.env.DUMP_STEPS_PARSER === 'typescript') {
		const result = tsParser.parseForESLint(text, {
			ecmaVersion: 'latest',
			sourceType: 'module',
			range: true,
			loc: true,
			tokens: true,
			comment: true,
			filePath: file,
			ecmaFeatures: {jsx: ext === '.tsx' || ext === '.jsx'},
		});
		return {parser: 'typescript', ast: result.ast, visitorKeys: result.visitorKeys};
	}
	const sourceType = sourceTypeOf(ext, text);
	const ast = espree.parse(text, {
		ecmaVersion: 'latest',
		sourceType: sourceType === 'commonjs' ? 'script' : sourceType,
		range: true,
		loc: true,
		tokens: true,
		comment: true,
		ecmaFeatures: {jsx: ext === '.jsx', globalReturn: sourceType === 'commonjs'},
	});
	return {parser: 'espree', ast, visitorKeys: evk.KEYS};
}

for (const line of fileList.split(/\r?\n/u)) {
	const file = line.trim();
	if (!file) {
		continue;
	}
	let record;
	try {
		const text = fs.readFileSync(file, 'utf8');
		const {parser, ast, visitorKeys} = parse(file, text);
		const sourceCode = new SourceCode({text, ast, visitorKeys});
		record = {file, parser, steps: sourceCode.traverse().map(stepText)};
	} catch (e) {
		record = {file, error: String(e && e.message || e).split('\n')[0]};
	}
	fs.writeSync(out, JSON.stringify(record) + '\n');
}
fs.closeSync(out);
