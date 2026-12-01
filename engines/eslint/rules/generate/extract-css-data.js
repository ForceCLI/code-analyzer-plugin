#!/usr/bin/env node
// Writes the data of the rules of @eslint/css 0.9.0 that the Go port
// (rules/css) embeds:
//
//   lexer_data.json: the syntax definitions of the default lexer of
//   @eslint/css-tree 3.6.9 (mdn-data 2.23.0 with CSSTree's patch, the
//   module data.js), which no-invalid-properties and no-invalid-at-rules
//   match values with: the syntax strings of the types, the properties and
//   the preludes and descriptors of the at-rules. The generic types and
//   units of the lexer are part of the Go port.
//
//   baseline_data.json: the Baseline status of the features use-baseline
//   checks (the generated data of the plugin's dist/esm/index.js, from the
//   web-features package): properties, at-rules, media conditions, types,
//   selectors, property values, and the named colors it skips.
//
// Usage:
//   node extract-css-data.js <node_modules folder> <output folder>
//
// <node_modules folder> is code analyzer's node_modules folder.

'use strict';

const fs = require('node:fs');
const path = require('node:path');

const [nodeModules, outputFolder] = process.argv.slice(2);
if (!nodeModules || !outputFolder) {
	console.error('usage: node extract-css-data.js <node_modules folder> <output folder>');
	process.exit(2);
}

const cssTreeDir = path.join(nodeModules, '@eslint/css-tree');
const dataModule = require(path.join(cssTreeDir, 'cjs/data.cjs'));
const data = dataModule.default || dataModule;

const lexerData = {
	version: require(path.join(cssTreeDir, 'package.json')).version,
	types: data.types,
	properties: data.properties,
	atrules: {},
};
for (const [name, atrule] of Object.entries(data.atrules)) {
	lexerData.atrules[name] = {
		prelude: atrule.prelude || null,
		descriptors: atrule.descriptors || null,
	};
}

// The generated data of use-baseline is a sequence of const declarations
// between the BASELINE_HIGH constant and the SupportedProperty class.
const pluginFile = path.join(nodeModules, '@eslint/css/dist/esm/index.js');
const source = fs.readFileSync(pluginFile, 'utf8');
const start = source.indexOf('const BASELINE_HIGH');
const end = source.indexOf('class SupportedProperty');
if (start === -1 || end === -1) {
	throw new Error('the baseline data of use-baseline was not found in ' + pluginFile);
}
const baseline = new Function(source.slice(start, end) + `
	return {properties, atRules, mediaConditions, types, selectors, propertyValues, namedColors};`)();
const entries = (map) => Object.fromEntries(map);
const baselineData = {
	version: require(path.join(nodeModules, '@eslint/css/package.json')).version,
	properties: entries(baseline.properties),
	atRules: entries(baseline.atRules),
	mediaConditions: entries(baseline.mediaConditions),
	types: entries(baseline.types),
	selectors: entries(baseline.selectors),
	propertyValues: Object.fromEntries([...baseline.propertyValues].map(([k, v]) => [k, entries(v)])),
	namedColors: [...baseline.namedColors],
};

fs.mkdirSync(outputFolder, {recursive: true});
fs.writeFileSync(path.join(outputFolder, 'lexer_data.json'), JSON.stringify(lexerData, null, '\t') + '\n');
fs.writeFileSync(path.join(outputFolder, 'baseline_data.json'), JSON.stringify(baselineData, null, '\t') + '\n');
console.log(`lexer_data.json: ${Object.keys(lexerData.types).length} types, ${Object.keys(lexerData.properties).length} properties, ${Object.keys(lexerData.atrules).length} at-rules`);
console.log(`baseline_data.json: ${Object.keys(baselineData.properties).length} properties`);
