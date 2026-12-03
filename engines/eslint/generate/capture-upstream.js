#!/usr/bin/env node
// Runs describeRules of the upstream eslint engine 0.48.0 for many
// configurations and workspaces and writes the names of the rules it
// describes to ../testdata/upstream_describe_cases.json, which
// TestDescribeRules_matches_the_upstream_engine compares with this port.
//
// Usage:
//   node capture-upstream.js [node_modules folder] [output file]
// The folder may also be given in ESLINT_ENGINE_NODE_MODULES; it is the
// node_modules folder of @salesforce/plugin-code-analyzer 5.17.0.
//
// To keep the file small, each case stores its rule names as a bit set
// over the sorted list of every name any case describes: a hexadecimal
// string in which bit i (the low bit of character i/4 counts first) is
// set when names[i] is described.

'use strict';

const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const nodeModules = path.resolve(process.argv[2] || process.env.ESLINT_ENGINE_NODE_MODULES || '');
if (!process.argv[2] && !process.env.ESLINT_ENGINE_NODE_MODULES) {
	console.error('usage: node capture-upstream.js <node_modules folder> [output file]');
	process.exit(2);
}
const outputFile = path.resolve(process.argv[3] || path.join(__dirname, '..', 'testdata', 'upstream_describe_cases.json'));

const engineDist = path.join(nodeModules, '@salesforce', 'code-analyzer-eslint-engine', 'dist');
const {ESLintEnginePlugin} = require(path.join(engineDist, 'index.js'));
const {DEFAULT_CONFIG} = require(path.join(engineDist, 'config.js'));
const {Workspace} = require(require.resolve('@salesforce/code-analyzer-engine-api', {paths: [nodeModules]}));

const flagNames = ['disable_javascript_base_config', 'disable_lwc_base_config', 'disable_slds_base_config',
	'disable_typescript_base_config', 'disable_react_base_config'];

const extensionVariants = [
	{},
	{javascript: []},
	{typescript: []},
	{html: []},
	{css: []},
	{javascript: [], typescript: [], html: [], css: [], other: []},
	{javascript: ['.jsx']},
	{javascript: ['.js']},
	{javascript: ['.mjs', '.cjs']},
	{javascript: ['.foo', '.jsx']},
	{typescript: ['.tsx']},
	{javascript: [], typescript: ['.tsx'], html: [], css: [], other: []},
	{other: ['.other']},
];

// Workspaces are lists of files, relative to a new folder.  The file
// contents do not matter to describeRules.
const workspaces = [
	['a.js'],
	['a.jsx'],
	['a.cjs', 'b.mjs'],
	['a.ts'],
	['a.tsx'],
	['a.html'],
	['a.cmp'],
	['a.css'],
	['a.scss'],
	['a.txt'],
	['A.JS'],
	['A.TS', 'b.Html'],
	['src/lwc/c/c.js', 'src/lwc/c/c.html', 'src/aura/a/a.cmp'],
	['node_modules/x/a.js', 'b.ts'],
];

function flagsFor(mask) {
	const flags = {};
	flagNames.forEach((name, i) => {
		flags[name] = (mask & (1 << i)) !== 0;
	});
	return flags;
}

async function describe(config, workspace) {
	const engine = await new ESLintEnginePlugin().createEngine('eslint', config);
	const workingFolder = fs.mkdtempSync(path.join(os.tmpdir(), 'eslint-capture-work-'));
	try {
		const descriptions = await engine.describeRules({logFolder: os.tmpdir(), workingFolder, workspace});
		return {rules: descriptions.map(d => d.name)};
	} catch (error) {
		// Keep the message without the stack trace and the ESLint options,
		// which this port does not reproduce.
		const message = error.message.split('\n\nESLint options used:')[0]
			.split('\n').filter(line => !/^\s*\|\s+at /.test(line)).join('\n');
		return {rules: [], error: message};
	} finally {
		fs.rmSync(workingFolder, {recursive: true, force: true});
	}
}

async function main() {
	const root = fs.mkdtempSync(path.join(os.tmpdir(), 'eslint-capture-'));
	const configRoot = path.join(root, 'config-root');
	fs.mkdirSync(configRoot);
	process.chdir(configRoot);
	const cases = [];
	try {
		for (let mask = 0; mask < 32; mask++) {
			for (const extensions of extensionVariants) {
				const config = {...DEFAULT_CONFIG, ...flagsFor(mask), config_root: configRoot,
					file_extensions: {...DEFAULT_CONFIG.file_extensions, ...extensions}};
				cases.push({flags: flagsFor(mask), file_extensions: extensions, ...await describe(config, undefined)});
			}
		}
		for (const [index, files] of workspaces.entries()) {
			const folder = path.join(root, 'ws' + index);
			for (const file of files) {
				fs.mkdirSync(path.dirname(path.join(folder, file)), {recursive: true});
				fs.writeFileSync(path.join(folder, file), '\n');
			}
			// The workspace lists the files themselves, as node_modules
			// folders are left out of a folder given to a workspace.
			const absFiles = files.map(f => path.join(folder, f));
			for (const mask of [0, 1, 2, 3, 8, 16, 31]) {
				const config = {...DEFAULT_CONFIG, ...flagsFor(mask), config_root: configRoot};
				cases.push({flags: flagsFor(mask), file_extensions: {}, workspace: files,
					...await describe(config, new Workspace('id', absFiles))});
			}
		}
	} finally {
		process.chdir(__dirname);
		fs.rmSync(root, {recursive: true, force: true});
	}

	const names = [...new Set(cases.flatMap(c => c.rules))].sort();
	const index = new Map(names.map((name, i) => [name, i]));
	const output = {
		names,
		cases: cases.map(c => {
			const nibbles = new Array(Math.ceil(names.length / 4)).fill(0);
			for (const name of c.rules) {
				const i = index.get(name);
				nibbles[i >> 2] |= 1 << (i & 3);
			}
			const entry = {flags: c.flags, file_extensions: c.file_extensions};
			if (c.workspace) {
				entry.workspace = c.workspace;
			}
			if (c.error) {
				entry.error = c.error.split(root).join('<root>');
			}
			entry.count = c.rules.length;
			entry.rules = nibbles.map(n => n.toString(16)).join('');
			return entry;
		}),
	};
	fs.writeFileSync(outputFile, JSON.stringify(output, null, '\t') + '\n');
	console.error(`wrote ${output.cases.length} cases over ${names.length} rule names to ${outputFile}`);
}

main().catch(error => {
	console.error(error);
	process.exit(1);
});
