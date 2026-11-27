#!/usr/bin/env node
// Extracts the language options that ESLint 9 computes for the files the
// eslint engine of code analyzer 5.16.0 scans, with the engine's base
// configuration.
//
// Usage:
//   node extract-language-options.js [node_modules folder]
// The folder may also be given in ESLINT_ENGINE_NODE_MODULES.
//
// It writes ../language_options.json: for each file extension of the
// engine's default file_extensions, the ecmaVersion, sourceType, the
// parser, the number of globals, and the JSON-serializable parser
// options, settings and linter options of ESLint's
// calculateConfigForFile. The globals themselves are in the scope
// analysis port (engines/eslint/scope).

'use strict';

const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const nodeModules = path.resolve(process.argv[2] || process.env.ESLINT_ENGINE_NODE_MODULES || '');
if (!process.argv[2] && !process.env.ESLINT_ENGINE_NODE_MODULES) {
	console.error('usage: node extract-language-options.js <node_modules folder>');
	process.exit(2);
}
const outputFile = path.join(__dirname, '..', 'language_options.json');

function req(name) {
	return require(require.resolve(name, {paths: [nodeModules]}));
}

const {ESLint} = req('eslint');
const {BaseConfigFactory} = req('@salesforce/code-analyzer-eslint-engine/dist/base-config.js');
const engineConfig = req('@salesforce/code-analyzer-eslint-engine/dist/config.js');

function parserName(parser) {
	if (!parser) {
		return null;
	}
	const meta = parser.meta || {};
	if (meta.name) {
		return meta.name;
	}
	return parser.name || 'unknown';
}

function serializable(value) {
	return JSON.parse(JSON.stringify(value, (key, v) => {
		if (typeof v === 'function') {
			return undefined;
		}
		if (key === 'presets' || key === 'tsconfigRootDir') {
			return undefined;
		}
		return v;
	}) ?? 'null');
}

async function main() {
	const config = {...engineConfig.DEFAULT_CONFIG, config_root: os.tmpdir()};
	const baseConfigArray = new BaseConfigFactory(config).createBaseConfigArray();
	const cwd = fs.mkdtempSync(path.join(os.tmpdir(), 'eslint-lang-'));
	const eslint = new ESLint({cwd, baseConfig: baseConfigArray, overrideConfigFile: true, errorOnUnmatchedPattern: false});
	const extensions = [...config.file_extensions.javascript, ...config.file_extensions.typescript];
	const result = {};
	for (const ext of extensions) {
		const file = path.join(cwd, 'file' + ext);
		const computed = await eslint.calculateConfigForFile(file);
		const lo = computed.languageOptions;
		result[ext] = {
			ecmaVersion: lo.ecmaVersion,
			sourceType: lo.sourceType,
			parser: parserName(lo.parser),
			parserOptions: serializable(lo.parserOptions),
			globalCount: Object.keys(lo.globals || {}).length,
			settings: serializable(computed.settings || {}),
			linterOptions: serializable(computed.linterOptions || {}),
		};
	}
	fs.writeFileSync(outputFile, JSON.stringify(result, null, 1) + '\n');
	fs.rmSync(cwd, {recursive: true, force: true});
}

main().catch(err => {
	console.error(err);
	process.exit(1);
});
