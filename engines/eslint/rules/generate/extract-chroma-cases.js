#!/usr/bin/env node
// Records what chroma-js 3.2.0, as @salesforce-ux/eslint-plugin-slds loads
// it (dist/chroma.cjs), gives for chroma.valid, chroma(s).hex() and
// chroma.deltaE on the strings the SLDS rules give it: the keys of
// valueToStylingHooks.cosmos.json and a list of colors and non-colors, as
// the expected values of the Go port's tests (rules/slds/chroma_test.go).
//
// Usage:
//   node extract-chroma-cases.js <node_modules folder> <output file>
'use strict';

const fs = require('node:fs');
const path = require('node:path');

const [nodeModules, output] = process.argv.slice(2);
if (!nodeModules || !output) {
	console.error('usage: node extract-chroma-cases.js <node_modules folder> <output file>');
	process.exit(2);
}
const chroma = require(path.join(nodeModules, 'chroma-js'));
const metadata = require(path.join(nodeModules, '@salesforce-ux/sds-metadata'));

const strings = [
	...Object.keys(metadata.valueToStylingHooksCosmos),
	'red', 'RED', 'Red', 'white', 'transparent', 'TRANSPARENT', 'currentColor', 'inherit', 'none', 'solid', 'add', 'fade', 'bad', 'cafe',
	'ff0000', '#ff0000', '#FF0000', '#f00', '#f008', '#ff000080', '#12345678', '#0000', '#00000000', '#ccc', '#abcd', '#abcde', '#1234567', 'abc', 'abcdefgh',
	'rgb(0,112,210)', 'rgb(0, 112, 210)', 'rgb( 0 , 112 , 210 )', 'rgb(0 112 210)', 'rgb(0 0 0/50%)', 'rgb(0 0 0 / 0.5)', 'rgb(100%, 50%, 0%)', 'rgb(300,0,0)', 'rgb(-1,0,0)',
	'rgba(0,0,0,.1)', 'rgba(0,0,0,0.1)', 'rgba(0, 0, 0, 0.5)', 'rgba(255,255,255,1)', 'rgba(0,0,0,50%)', 'RGB(1,2,3)', 'rgb(none 0 0)',
	'hsl(210deg 50% 40%/0.5)', 'hsl(210, 50%, 40%)', 'hsl(0,100%,50%)', 'hsla(0,100%,50%,0.5)', 'hsla(120, 100%, 25%, .3)', 'hsl(none 0% 0%)',
	'lab(50 20 30)', 'lab(50% 20% -30%)', 'lch(50 30 200)', 'lch(50% 30 200deg)', 'oklab(0.5 0.1 -0.1)', 'oklch(0.7 0.1 200)', 'oklch(70% 0.1 200)',
	'#0176d3', '#0176D3', '#032d60', '#c9c9c9', '#747474', '#ffffff', '#000', '#e5e5e5', '#fafaf9', '#3e3e3c', '#706e6b', '#dddbda', '#16325c', '#54698d',
	'constructor', 'toString', '', ' red ', 'rgb(0,112,210 )', 'blue', 'ALICEBLUE', 'rebeccapurple',
];
const valid = [];
for (const s of strings) {
	let hex = null;
	const isValid = chroma.valid(s);
	if (isValid) {
		try {
			hex = chroma(s).hex();
		} catch (e) {
			hex = null;
		}
	}
	valid.push({string: s, valid: isValid, hex});
}
const targets = ['#0176d3', '#ff0000', '#ffffff', '#000000', '#3e3e3c', '#ff000080', '#c9c9c9', '#0b5cab'];
const deltaE = [];
for (const s of strings) {
	if (!chroma.valid(s)) {
		continue;
	}
	for (const t of targets) {
		deltaE.push({a: s, b: t, deltaE: chroma.deltaE(s, t)});
	}
}
fs.writeFileSync(output, JSON.stringify({valid, deltaE}, null, 1) + '\n');
console.log(`${valid.length} strings, ${deltaE.length} pairs`);
