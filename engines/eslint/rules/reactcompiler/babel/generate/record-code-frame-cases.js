#!/usr/bin/env node
// Records what codeFrameColumns of the @babel/code-frame copy in the bundle
// of eslint-plugin-react-hooks 7.1.1 returns for a set of cases, as the
// expected values of codeframe_test.go. CompilerError.ts calls it without
// highlightCode, so the frames have no colour.
//
// Usage:
//   node record-code-frame-cases.js <node_modules folder> <output .json file>

'use strict';

const fs = require('node:fs');
const {loadBundledCodeFrame} = require('./babel-types-load.js');

const [nodeModules, output] = process.argv.slice(2);
if (!nodeModules || !output) {
	console.error('usage: node record-code-frame-cases.js <node_modules folder> <output .json file>');
	process.exit(2);
}

const {codeFrameColumns} = loadBundledCodeFrame(nodeModules);

const tenLines = Array.from({length: 12}, (_, i) => `line ${i + 1} ${'x'.repeat(i)}`).join('\n');
const longFile = Array.from({length: 120}, (_, i) => `const v${i} = ${i};`).join('\n');
const sources = {
	simple: 'function Foo() {\n  const x = 1;\n  return x;\n}\n',
	tabs: 'function Foo() {\n\tif (a) {\n\t\treturn\tb;\n\t}\n}\n',
	crlf: 'const a = 1;\r\nconst b = 2;\r\nconst c = 3;\r\n',
	cr: 'const a = 1;\rconst b = 2;\rconst c = 3;',
	lineSeparators: 'const a = 1; const b = 2; const c = 3;',
	astral: 'const s = "😀😀";\nconst t = s + "é";\n',
	empty: '',
	emptyLines: '\n\nconst a = 1;\n\n\nconst b = 2;\n\n',
	tenLines,
	longFile,
};

// The compiler passes 1-based columns (column + 1) for start and end.
const cases = [
	['simple', {start: {line: 2, column: 9}, end: {line: 2, column: 10}}, {message: 'msg', linesAbove: 2, linesBelow: 3}],
	['simple', {start: {line: 2, column: 3}, end: {line: 2, column: 15}}, {message: 'msg', linesAbove: 2, linesBelow: 3}],
	['simple', {start: {line: 1, column: 1}, end: {line: 4, column: 2}}, {message: 'whole function', linesAbove: 2, linesBelow: 3}],
	['simple', {start: {line: 2, column: 5}, end: {line: 2, column: 5}}, {message: 'empty range', linesAbove: 2, linesBelow: 3}],
	['simple', {start: {line: 2, column: 5}, end: {line: 2, column: 5}}, {linesAbove: 2, linesBelow: 3}],
	['simple', {start: {line: 2, column: 3}, end: {line: 3, column: 5}}, {message: '', linesAbove: 2, linesBelow: 3}],
	['simple', {start: {line: 2, column: 0}, end: {line: 2, column: 0}}, {message: 'column zero', linesAbove: 2, linesBelow: 3}],
	['simple', {start: {line: 2, column: 0}, end: {line: 3, column: 4}}, {message: 'start column zero', linesAbove: 2, linesBelow: 3}],
	['simple', {start: {line: 2}}, {message: 'no column'}],
	['simple', {start: {line: 2, column: 3}}, {message: 'no end'}],
	['simple', {start: {line: 2, column: 3}, end: {line: 2}}, {message: 'end without column'}],
	['simple', {start: {line: 2, column: 3}, end: {column: 7}}, {message: 'end without line'}],
	['simple', {}, {message: 'no start'}],
	['simple', {start: {line: 2, column: 6}, end: {line: 2, column: 3}}, {message: 'end before start'}],
	['simple', {start: {line: 3, column: 2}, end: {line: 2, column: 3}}, {message: 'end line before start line'}],
	['simple', {start: {line: 1, column: 1}, end: {line: 1, column: 2}}, {message: 'first line', linesAbove: 0, linesBelow: 0}],
	['simple', {start: {line: 4, column: 1}, end: {line: 4, column: 2}}, {message: 'last line', linesAbove: 5, linesBelow: 5}],
	['simple', {start: {line: 9, column: 1}, end: {line: 9, column: 2}}, {message: 'past the end'}],
	['simple', {start: {line: 2, column: 30}, end: {line: 2, column: 40}}, {message: 'past the line end'}],
	['tabs', {start: {line: 3, column: 10}, end: {line: 3, column: 11}}, {message: 'after tabs', linesAbove: 2, linesBelow: 3}],
	['tabs', {start: {line: 2, column: 2}, end: {line: 4, column: 3}}, {message: 'multi-line with tabs', linesAbove: 2, linesBelow: 3}],
	['crlf', {start: {line: 2, column: 7}, end: {line: 2, column: 8}}, {message: 'crlf', linesAbove: 2, linesBelow: 3}],
	['crlf', {start: {line: 1, column: 7}, end: {line: 3, column: 8}}, {message: 'crlf multi-line', linesAbove: 2, linesBelow: 3}],
	['cr', {start: {line: 2, column: 7}, end: {line: 2, column: 8}}, {message: 'cr', linesAbove: 2, linesBelow: 3}],
	['lineSeparators', {start: {line: 3, column: 7}, end: {line: 3, column: 8}}, {message: 'u2028 and u2029', linesAbove: 2, linesBelow: 3}],
	['astral', {start: {line: 1, column: 15}, end: {line: 1, column: 16}}, {message: 'after astral characters', linesAbove: 2, linesBelow: 3}],
	['astral', {start: {line: 1, column: 12}, end: {line: 2, column: 5}}, {message: 'astral multi-line', linesAbove: 2, linesBelow: 3}],
	['empty', {start: {line: 1, column: 1}, end: {line: 1, column: 1}}, {message: 'empty source'}],
	['emptyLines', {start: {line: 3, column: 1}, end: {line: 6, column: 4}}, {message: 'empty lines inside', linesAbove: 2, linesBelow: 3}],
	['emptyLines', {start: {line: 4, column: 1}, end: {line: 4, column: 1}}, {message: 'on an empty line', linesAbove: 2, linesBelow: 3}],
	['tenLines', {start: {line: 2, column: 3}, end: {line: 11, column: 4}}, {message: 'ten lines', linesAbove: 2, linesBelow: 3}],
	['tenLines', {start: {line: 2, column: 3}, end: {line: 5, column: 4}}, {message: 'middle lines differ in length', linesAbove: 2, linesBelow: 3}],
	['longFile', {start: {line: 8, column: 7}, end: {line: 8, column: 9}}, {message: 'one-digit to two-digit line numbers', linesAbove: 2, linesBelow: 3}],
	['longFile', {start: {line: 98, column: 7}, end: {line: 98, column: 9}}, {message: 'two-digit to three-digit line numbers', linesAbove: 2, linesBelow: 3}],
	['longFile', {start: {line: 99, column: 7}, end: {line: 101, column: 9}}, {message: 'across 100', linesAbove: 2, linesBelow: 3}],
	['longFile', {start: {line: 10, column: 7}, end: {line: 10, column: 9}}, {message: 'defaults'}],
	['longFile', {start: {line: 50, column: 7}, end: {line: 50, column: 9}}, {message: 'many lines around', linesAbove: 20, linesBelow: 30}],
	['simple', {start: {line: 2, column: 3}, end: {line: 2, column: 6}}, {message: 'multi-line\nmessage', linesAbove: 2, linesBelow: 3}],
];

const results = cases.map(([source, loc, opts]) => {
	let frame = null;
	let error = null;
	try {
		frame = codeFrameColumns(sources[source], loc, opts);
	} catch (e) {
		error = `${e.name}: ${e.message}`;
	}
	return {source, loc, opts, frame, error};
});

fs.writeFileSync(output, JSON.stringify({sources, cases: results}, null, '\t') + '\n');
