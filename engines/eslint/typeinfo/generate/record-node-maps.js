#!/usr/bin/env node
// Records typescript-estree's esTreeNodeToTSNodeMap and
// tsNodeToESTreeNodeMap for TypeScript sources, as the expected values of
// the typeinfo package's pairing of skyfire's ESTree nodes with
// TypeScript's syntax tree.
//
// Usage:
//   node record-node-maps.js <node_modules folder> <output file> <input>...
//
// An input is a TypeScript file, or a JSON file of recorded rule cases
// ({cases: [{code, filename}]}), whose distinct snippets are recorded. For
// each source, the output has the ESTree nodes in visitor key order with
// [type, start, end, TypeScript kind, TypeScript start, TypeScript end,
// reverse]: the kind (SyntaxKind name) and the range (getStart() and end)
// of the node that esTreeNodeToTSNodeMap gives, or nulls, and whether
// tsNodeToESTreeNodeMap gives the ESTree node back for it (1 or 0).

'use strict';

const fs = require('node:fs');

const [nodeModules, output, ...inputs] = process.argv.slice(2);
if (!nodeModules || !output || inputs.length === 0) {
	console.error('usage: node record-node-maps.js <node_modules folder> <output file> <input>...');
	process.exit(2);
}
// typescript-estree and its packages are resolved from
// @typescript-eslint/parser, as the eslint engine loads them; in code
// analyzer 5.17.0 the copies at the top of node_modules are an older version.
const parserDir = require.resolve('@typescript-eslint/parser/package.json', {paths: [nodeModules]});
const resolveInstalled = (request) => require.resolve(request, {paths: [require.resolve('@typescript-eslint/typescript-estree', {paths: [parserDir]})]});
const estree = require(require.resolve('@typescript-eslint/typescript-estree', {paths: [parserDir]}));
const {visitorKeys} = require(resolveInstalled('@typescript-eslint/visitor-keys'));
const ts = require(resolveInstalled('typescript'));

// kindNames names each SyntaxKind value, without the First and Last
// markers that share values with other kinds.
const kindNames = {};
for (const [name, value] of Object.entries(ts.SyntaxKind)) {
	if (typeof value === 'number' && !(value in kindNames && /^(First|Last)/.test(name))) {
		if (!(value in kindNames) || /^(First|Last)/.test(kindNames[value])) {
			kindNames[value] = name;
		}
	}
}

const sources = [];
const seen = new Set();
for (const input of inputs) {
	if (input.endsWith('.json')) {
		for (const c of JSON.parse(fs.readFileSync(input, 'utf8')).cases) {
			const filename = c.filename && c.filename.endsWith('.tsx') ? 'react.tsx' : 'file.ts';
			const key = filename + '\0' + c.code;
			if (!seen.has(key)) {
				seen.add(key);
				sources.push({filename, code: c.code});
			}
		}
	} else {
		sources.push({filename: input, code: fs.readFileSync(input, 'utf8').replace(/^﻿/, '')});
	}
}

const cases = [];
let failed = 0;
for (const {filename, code} of sources) {
	let result;
	try {
		result = estree.parseAndGenerateServices(code, {
			filePath: filename,
			jsx: filename.endsWith('.tsx'),
			loc: true,
			range: true,
			tokens: false,
			comment: false,
			preserveNodeMaps: true,
		});
	} catch {
		failed++;
		continue;
	}
	const {esTreeNodeToTSNodeMap, tsNodeToESTreeNodeMap} = result.services;
	const nodes = [];
	const visit = (node) => {
		const t = esTreeNodeToTSNodeMap.get(node);
		nodes.push(t
			? [node.type, node.range[0], node.range[1], kindNames[t.kind], t.getStart(), t.end, tsNodeToESTreeNodeMap.get(t) === node ? 1 : 0]
			: [node.type, node.range[0], node.range[1], null, null, null, 0]);
		for (const key of visitorKeys[node.type] || []) {
			const child = node[key];
			if (Array.isArray(child)) {
				child.forEach(c => c && visit(c));
			} else if (child && typeof child.type === 'string') {
				visit(child);
			}
		}
	};
	visit(result.ast);
	cases.push({filename, code, nodes});
}
fs.writeFileSync(output, JSON.stringify({cases}) + '\n');
console.log(`${cases.length} sources recorded, ${failed} did not parse`);
