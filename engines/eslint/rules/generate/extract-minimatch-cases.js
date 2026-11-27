#!/usr/bin/env node
// Records what minimatch gives for a table of patterns and paths, as the
// expected values of the tests of the Go port (rules/minimatch): minimatch
// 9 with its default options, as @lwc/eslint-plugin-lwc uses it, and with
// {dot: true}. (@lwc/eslint-plugin-lwc-platform's no-inline-disable uses
// minimatch 5 with {dot: true}, which differs from 9 for POSIX classes and
// for "." and ".."; the port follows 9.)
//
// Usage:
//   node extract-minimatch-cases.js <node_modules folder> <output file>

'use strict';

const fs = require('node:fs');
const path = require('node:path');

const [nodeModules, outputFile] = process.argv.slice(2);
if (!nodeModules || !outputFile) {
	console.error('usage: node extract-minimatch-cases.js <node_modules folder> <output file>');
	process.exit(2);
}

const lwcDir = path.dirname(require.resolve('@lwc/eslint-plugin-lwc/package.json', {paths: [nodeModules]}));
const {Minimatch} = require(require.resolve('minimatch', {paths: [lwcDir]}));

const patterns = [
	'adapter', 'getFoo', 'default', '*', '**', 'get*', '*Adapter', '*Api', 'lightning/**', '@salesforce/**',
	'commerce/*Api', 'experience/*Api', '@salesforce/apex/*', '@salesforce/apex*', '@salesforce/apex*/*',
	'@salesforce/apex/**', '@salesforce/commerce/*Api!(Internal)', '@salesforce/apex/Foo.Namespace',
	'a?c', 'a[bc]d', 'a[!b]d', 'a[^b]d', 'a[a-c]d', '[[:alpha:]]x', 'a\\*b', '{a,b}c', 'x{1..3}', 'x{a..c}y',
	'@(foo|bar)', '?(foo)bar', '*(ab)', '+(ab)c', '!(foo)', 'a/!(b)/c', 'a/**/b', '**/b', '.*', '*.js',
	'!a', '#comment', '', 'a/', 'a/*', '*/*', 'a/**/*.js', 'force/*', 'src/**/*.js', '**/*.js',
	'a{b,c{d,e}}f', '[a-', 'a[]b', 'lightning/ui*Api', '@(a|b)*', 'x+(y|z)', '*(a|b)c',
];
const paths = [
	'adapter', 'getFoo', 'getfoo', 'default', '', 'foo', '.foo', 'lightning', 'lightning/', 'lightning/uiRecordApi',
	'lightning/a/b', '@salesforce/apex', '@salesforce/apex/Foo.bar', '@salesforce/apexContinuation/Foo.bar',
	'@salesforce/apex/Foo.Namespace', '@salesforce/commerce/cartApi', '@salesforce/commerce/cartApiInternal',
	'@salesforce/commerce/cartApiFoo', 'commerce/cartApi', 'commerce/Api', 'experience/cmsDeliveryApi',
	'getRecordAdapter', 'Adapter', 'abc', 'abd', 'acd', 'add', 'aad', 'ax', 'Zx', '1x', 'a*b', 'axb', 'ac', 'bc', 'cc',
	'x1', 'x2', 'x4', 'xay', 'xby', 'xdy', 'foo', 'bar', 'baz', 'foobar', 'ababc', 'abab', 'abc',
	'a/b/c', 'a/foo/c', 'a/b', 'a/x/b', 'a/x/y/b', 'b', 'x/b', '.x/b', '.js', 'a.js', 'a/b.js', 'a/.b.js',
	'a', 'a/', 'a/a', 'a/.a', 'force/x', 'force/.x', 'src/a/b.js', 'src/.a/b.js', 'abf', 'acdf', 'acef', 'acf',
	'[a-', 'a[]b', 'ab', 'lightning/uiFooApi', 'aaa', 'bzz', 'cz', 'xy', 'xyz', 'xyzzy', 'c', 'ac', 'abac', '.', '..',
	'a/.', 'a/..',
];

const cases = [];
for (const pattern of patterns) {
	for (const p of paths) {
		cases.push({
			pattern,
			path: p,
			match: new Minimatch(pattern).match(p),
			matchDot: new Minimatch(pattern, {dot: true}).match(p),
		});
	}
}
fs.writeFileSync(outputFile, JSON.stringify(cases, null, 1) + '\n');
console.log(`${cases.length} cases`);
