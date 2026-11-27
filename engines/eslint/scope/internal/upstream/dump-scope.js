#!/usr/bin/env node
// Dumps the scope analysis that ESLint 9.39.5 gives its rules, for files
// linted with the base configuration of the upstream eslint engine 0.47.0
// (code analyzer 5.16.0). TestUpstreamParity compares the dumps with the
// scope package.
//
// Usage:
//   node dump-scope.js [--nm <node_modules folder>] [--mode default|espree|ts] [--as <extension>] files... > dump.jsonl
// The node_modules folder may also be given in ESLINT_ENGINE_NODE_MODULES;
// it is the node_modules folder of @salesforce/plugin-code-analyzer 5.16.0.
//
// Modes:
//   default: the engine's default configuration. Every JavaScript file is
//            parsed by @babel/eslint-parser, whose scope manager is
//            eslint-scope 5.1.1 with Babel's Referencer.
//   espree:  the configuration the engine builds when the LWC base
//            configuration is disabled and ".js" is not a JavaScript
//            extension: espree with JSX, and ESLint's eslint-scope 8.4.0. A
//            ".js" file is linted as ".mjs" (sourceType module); ".cjs" files
//            have sourceType commonjs.
//   ts:      the TypeScript configuration without type information:
//            @typescript-eslint/parser and @typescript-eslint/scope-manager.
//
// --as lints every file as if its extension were the given one, such as
// .cjs.
//
// Each output line is a JSON object {file, mode, ext, error} or {file,
// mode, ext, dump}; ext is the extension the file was linted with. Nodes
// are written as [type, start, end] with UTF-16 offsets.

'use strict';

const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const {dumpScopeManager} = require('./scope-dump.js');

let nodeModules = process.env.ESLINT_ENGINE_NODE_MODULES || '';
let mode = 'default';
let asExt = '';
const files = [];
const args = process.argv.slice(2);
for (let i = 0; i < args.length; i++) {
	if (args[i] === '--nm') {
		nodeModules = args[++i];
	} else if (args[i] === '--mode') {
		mode = args[++i];
	} else if (args[i] === '--as') {
		asExt = args[++i];
	} else {
		files.push(args[i]);
	}
}
if (!nodeModules) {
	console.error('usage: node dump-scope.js [--nm <node_modules folder>] [--mode default|espree|ts] files...');
	process.exit(2);
}
nodeModules = path.resolve(nodeModules);

const {Linter} = require(require.resolve('eslint', {paths: [nodeModules]}));
const engineDist = path.join(nodeModules, '@salesforce', 'code-analyzer-eslint-engine', 'dist');
const {BaseConfigFactory} = require(path.join(engineDist, 'base-config.js'));
const {DEFAULT_CONFIG} = require(path.join(engineDist, 'config.js'));

function engineConfig() {
	const fileExtensions = {...DEFAULT_CONFIG.file_extensions};
	const config = {...DEFAULT_CONFIG, file_extensions: fileExtensions};
	if (mode === 'espree') {
		config.disable_lwc_base_config = true;
		fileExtensions.javascript = ['.jsx', '.mjs', '.cjs'];
	} else if (mode === 'ts') {
		config.disable_typescript_base_config = true;
	}
	config.disable_react_base_config = true;
	config.disable_slds_base_config = true;
	return config;
}

let lastDump = null;
const dumpRule = {
	meta: {type: 'problem', schema: []},
	create(context) {
		return {
			'Program:exit'(node) {
				lastDump = dump(context.sourceCode, node);
			}
		};
	}
};

const configArray = new BaseConfigFactory(engineConfig()).createBaseConfigArray().map(c => {
	const copy = {...c};
	delete copy.rules;
	return copy;
});
configArray.push({
	plugins: {dump: {rules: {scope: dumpRule}}},
	rules: {'dump/scope': 'error'}
});

function virtualName(file) {
	const ext = asExt || path.extname(file);
	if (mode === 'espree' && ext === '.js') {
		return path.join(process.cwd(), 'input.mjs');
	}
	if (mode === 'ts' && !['.ts', '.tsx', '.mts', '.cts'].includes(ext)) {
		return path.join(process.cwd(), 'input.ts');
	}
	return path.join(process.cwd(), 'input' + ext);
}

function cachesOf(sourceCode) {
	const sym = Object.getOwnPropertySymbols(sourceCode).find(s => s.description === 'caches');
	return sym ? sourceCode[sym] : null;
}

function normalizeGlobal(value) {
	switch (value) {
		case 'off':
			return 'off';
		case true:
		case 'true':
		case 'writeable':
		case 'writable':
			return 'writable';
		default:
			return 'readonly';
	}
}

// hashGlobals returns the count and the SHA-1 of the names and normalized
// values of configured globals, in order.
function hashGlobals(entries) {
	const hash = crypto.createHash('sha1');
	for (const [name, value] of entries) {
		hash.update(name + '=' + normalizeGlobal(value) + '\n');
	}
	return {count: entries.length, sha1: hash.digest('hex')};
}

function dump(sourceCode, ast) {
	const out = dumpScopeManager(sourceCode.scopeManager, ast, sourceCode.visitorKeys, node => sourceCode.getScope(node));

	const caches = cachesOf(sourceCode);
	const vars = caches && caches.get('vars');
	const inlineGlobals = [];
	if (vars && vars.get('inlineGlobals')) {
		for (const [name, g] of Object.entries(vars.get('inlineGlobals'))) {
			inlineGlobals.push({name, value: g.value, comments: g.comments.map(c => c.range)});
		}
	}
	const configGlobals = vars && vars.get('configGlobals') ? Object.entries(vars.get('configGlobals')) : [];

	out.inlineGlobals = inlineGlobals;
	out.configGlobals = hashGlobals(configGlobals);
	out.exported = vars && vars.get('exportedVariables') ? Object.keys(vars.get('exportedVariables')) : [];
	return out;
}

const linter = new Linter({configType: 'flat'});
for (const file of files) {
	let text;
	try {
		text = fs.readFileSync(file, 'utf8');
	} catch (e) {
		process.stdout.write(JSON.stringify({file, mode, error: String(e.message)}) + '\n');
		continue;
	}
	lastDump = null;
	const name = virtualName(file);
	const ext = path.extname(name);
	let messages;
	try {
		messages = linter.verify(text, configArray, {filename: name});
	} catch (e) {
		process.stdout.write(JSON.stringify({file, mode, ext, error: String(e && e.message || e)}) + '\n');
		continue;
	}
	const fatal = messages.find(m => m.fatal);
	if (fatal || !lastDump) {
		process.stdout.write(JSON.stringify({file, mode, ext, error: fatal ? fatal.message : 'no dump'}) + '\n');
		continue;
	}
	process.stdout.write(JSON.stringify({file, mode, ext, dump: lastDump}) + '\n');
}
