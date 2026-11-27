#!/usr/bin/env node
// Records what @eslint-community/regexpp 4.12.2 gives for a table of
// patterns, flags and literals: the parsed AST (without parent links) or
// the error message and index, as the expected values of the Go tests.
//
// Usage:
//   node record-cases.js <node_modules folder> > ../testdata/cases.json

'use strict';

const path = require('node:path');

const nodeModules = process.argv[2];
if (!nodeModules) {
	console.error('usage: node record-cases.js <node_modules folder>');
	process.exit(2);
}
const {RegExpParser, RegExpValidator} = require(path.join(nodeModules, '@eslint-community/regexpp'));

const patterns = [
	'', 'a', 'abc', 'a|b|', '^a$', '\\b\\B', 'a*b+c?d{2}e{2,}f{2,3}g*?h+?i??j{1}?',
	'(a)(?:b)(?<n>c)\\1\\k<n>', '(?=a)(?!b)(?<=c)(?<!d)', '(?=a)*', '.', '\\d\\D\\s\\S\\w\\W',
	'[]', '[^]', '[a-z]', '[^a-z0-9_]', '[\\d-z]', '[a-]', '[-a]', '[\\b]', '\\0', '\\01', '\\1', '\\8',
	'\\x41', '\\x4', '\\u0041', '\\u{41}', '\\uD83D\\uDE00', '\\cA', '\\c1', '[\\c1]', '[\\c_]', '\\c', '\\k',
	'\\k<a>(?<a>x)', '(?<a>x)|(?<a>y)', '(?<a>x)(?<a>y)', '\\p{L}', '\\P{Script=Greek}', '\\p{Foo}',
	'\\p{RGI_Emoji}', '[\\p{RGI_Emoji}--\\q{a|bc}]', '[a&&b]', '[[a-z]--[aeiou]]', '[\\q{abc|d}]', '[^\\q{ab}]',
	'[a--]', '[&&]', '(', ')', '[', ']', '{', '}', 'a{2,1}', 'a**', '*', '+a', '?', 'a{', 'x{1', '\\',
	'(?i:a)', '(?i-m:a)', '(?-:a)', '(?ii:a)', '(?i-i:a)', '(?x:a)', '(?<n>a)\\k<m>', '(a)\\2',
	'\\u{110000}', '[z-a]', '[\\w-a]', '😀', '[😀]', '\\/', '\\-', '[\\-]', '\\a', 'a{1}{2}',
	'(?<𝒜>.)', '(?<\\u{1d49c}>.)', '(?<a\\uD835\\uDC9C>.)', 'a(?=b)?', '\\u{1F600}', '\x1f',
	' {2}', '[  ]', '\\t\\n\\v\\f\\r', '[\\s\\S]', '(?:)', '()', '\\p{Script_Extensions=Latin}', '\\p{General_Category=Lu}',
	'\\p{Lu}', '\\p{ASCII}', '\\p{Basic_Emoji}', '[[[a]]]', '[a[b]]', '[a-z&&[aeiou]]', '[\\q{}]',
];
const flagSets = [undefined, {unicode: false}, {unicode: true}, {unicodeSets: true}, {unicode: true, unicodeSets: true}];
const flagStrings = ['', 'gimsuyd', 'v', 'uv', 'gg', 'x', 'ii', 'dgimsvy'];
const literals = ['/a/', '/a/gu', '/[/]/', '/a', '', 'a', '/a/x', '/(/', '/\\p{L}/u', '/[a&&b]/v', '/a/uv'];
const versions = [undefined, 2015, 2017, 2018, 2020, 2022, 2024];

function strip(node) {
	if (Array.isArray(node)) {
		return node.map(strip);
	}
	if (node === null || typeof node !== 'object') {
		return node === Infinity ? 'Infinity' : node;
	}
	const out = {};
	for (const [k, v] of Object.entries(node)) {
		if (k === 'parent') {
			continue;
		}
		if (k === 'resolved') {
			out[k] = (Array.isArray(v) ? v : [v]).map(g => g.start);
			continue;
		}
		if (k === 'references') {
			out[k] = v.map(r => r.start);
			continue;
		}
		out[k] = strip(v);
	}
	return out;
}

function attempt(f) {
	try {
		return {result: strip(f())};
	} catch (e) {
		return {error: e.message, index: e.index};
	}
}

const cases = [];
for (const ecmaVersion of versions) {
	const parser = new RegExpParser(ecmaVersion ? {ecmaVersion} : undefined);
	for (const pattern of patterns) {
		for (const flags of flagSets) {
			if (ecmaVersion && flags !== flagSets[2] && flags !== undefined) {
				continue;
			}
			cases.push({kind: 'pattern', ecmaVersion: ecmaVersion ?? 0, source: pattern, flags: flags ?? null,
				...attempt(() => parser.parsePattern(pattern, 0, pattern.length, flags))});
		}
	}
	for (const flags of flagStrings) {
		cases.push({kind: 'flags', ecmaVersion: ecmaVersion ?? 0, source: flags,
			...attempt(() => parser.parseFlags(flags))});
	}
	for (const literal of literals) {
		cases.push({kind: 'literal', ecmaVersion: ecmaVersion ?? 0, source: literal,
			...attempt(() => parser.parseLiteral(literal))});
	}
}
// Strict mode, with the validator only.
for (const pattern of patterns) {
	const validator = new RegExpValidator({strict: true});
	cases.push({kind: 'strict', ecmaVersion: 0, source: pattern, flags: null,
		...attempt(() => { validator.validatePattern(pattern); return null; })});
}
process.stdout.write('[\n' + cases.map(c => JSON.stringify(c)).join(',\n') + '\n]\n');
