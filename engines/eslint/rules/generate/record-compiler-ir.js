#!/usr/bin/env node
// Records, for every case of the files that extract-react-compiler-cases.js
// writes (testdata/fixtures.json, testdata/plugin-tests.json and
// testdata/port-cases.json of package reactcompiler), what the React
// Compiler does in each pass, as the expected values of the per-pass tests
// of the port. The dumps are large (hundreds of kilobytes for a small
// component), so they are written to a folder outside the repository; the
// Go tests read them when an environment variable names that folder.
//
// For each case and each of its runs (the rule options of the run), the
// script does what eslint-plugin-react-hooks 7.1.1's RunReactCompiler.ts
// does, with the compiler build of build-react-compiler.sh in place of the
// compiler bundled in the plugin (the same source, commit 1ddff43c):
//
//   - merges the run's options over the rules' COMPILER_OPTIONS and calls
//     parsePluginOptions and validateEnvironmentConfig;
//   - parses the code with hermes-parser or @babel/parser (by the file
//     name's extension, with the plugin's options);
//   - calls @babel/core's transformFromAstSync with the compiler plugin and
//     a logger whose logEvent records the events and whose debugLogIRs
//     records the function after each pass: the HIR printed by
//     printFunctionWithOutlined, the reactive function printed by
//     printReactiveFunctionWithOutlined, the text of a "debug" value, or,
//     for the codegen result ("ast", a CodegenFunction), its JSON with the
//     keys of every object sorted (sortedJSON below).
//
// Unlike the plugin, the script compiles the file even when the plugin's
// mayContainReactCode check (on ESLint's AST) would skip it; the recording
// gives the result of that check computed on the compiler's AST, which has
// the same top-level statements, as mayContainReactCode.
//
// @babel/core, @babel/parser and hermes-parser are those of code analyzer's
// node_modules folder, the versions the plugin loads; the build gets the
// plugin bundle's copy of @babel/types (loadCompiler of
// react-compiler-recording.js).
//
// Output: <output folder>/<base>/<case>.<run>.json.gz for each case of
// <base>.json (case and run are 0-based indexes), a gzip-compressed JSON
// object:
//
//   {name, filename, options, counters, compilerParser, mayContainReactCode,
//    optionsError, parseError, thrown,
//    functions: [{id, loc, passes: [{kind, name, text}]}],
//    events: [{kind, fnLoc, ..., detail: {class, category, severity,
//             reason, description, primaryLocation, options, message}}]}
//
// A function starts at its "EnvironmentConfig" debug value, which the
// pipeline logs before lowering. "message" is
// detail.printErrorMessage(code, {eslint: true}), the text the rules
// report. Locations keep Babel's form ({start: {line, column, index}, end,
// filename, identifierName}); the compiler's GeneratedSource, a symbol
// without a description, is written as {"symbol": null}. <output folder>/<base>/index.json lists
// the cases with their number of functions, passes and events, and
// <output folder>/recording.json names the upstream bugs removed and the
// copy of @babel/types the build used ({withoutUpstreamBugs: [...],
// babelTypes: "bundled"}).
//
// "counters" holds the values of the compiler's process-wide counters
// when the run starts (typeCounter of Types.ts and nextAnonId of
// ObjectShape.ts). Every run of every cases file is recorded in one
// process, in the order of the files and their cases, so these values
// depend on the runs recorded before; the Go tests set the port's counters
// to them before compiling the run.
//
// Usage:
//   node record-compiler-ir.js [--without-upstream-bugs[=<bug>,...]] <node_modules folder> <compiler dist/index.js> <output folder> [--match <text>] <cases file>...
//
// --without-upstream-bugs records with the upstream bugs that package
// reactcompiler does not reproduce removed from the build (all of them, or
// the named ones; UPSTREAM_BUGS in react-compiler-recording.js). The Go
// tests compare the port with such a recording.
//
// --match records only the cases whose name contains <text>. For the
// files of package reactcompiler (see extract-react-compiler-cases.js for
// $N and $D; <dumps> is a folder outside the repository):
//
//   node record-compiler-ir.js --without-upstream-bugs $N $D <dumps> \
//     ../reactcompiler/testdata/fixtures.json ../reactcompiler/testdata/plugin-tests.json \
//     ../reactcompiler/testdata/port-cases.json

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const zlib = require('node:zlib');
const rec = require('./react-compiler-recording.js');

const args = process.argv.slice(2);
const withoutBugs = rec.upstreamBugsOption(args);
const [nodeModules, compilerDist, outputFolder] = args.splice(0, 3);
let match = null;
if (args[0] === '--match') {
	args.shift();
	match = args.shift();
}
if (!nodeModules || !compilerDist || !outputFolder || args.length === 0) {
	console.error('usage: node record-compiler-ir.js [--without-upstream-bugs[=<bug>,...]] <node_modules folder> <compiler dist/index.js> <output folder> [--match <text>] <cases file>...');
	process.exit(2);
}

const packages = rec.installed(nodeModules);
const compiler = rec.loadCompiler(nodeModules, compilerDist, withoutBugs);

// The mayContainReactCode check of RunReactCompiler.ts.
const COMPONENT_NAME_PATTERN = /^[A-Z]/;
const HOOK_NAME_PATTERN = /^use[A-Z0-9]/;
function checkTopLevelNode(node) {
	if (node.type === 'ComponentDeclaration' || node.type === 'HookDeclaration') {
		return true;
	}
	if (node.type === 'ExportNamedDeclaration') {
		return node.declaration != null && checkTopLevelNode(node.declaration);
	}
	if (node.type === 'ExportDefaultDeclaration') {
		const decl = node.declaration;
		if (decl.type === 'FunctionExpression' || decl.type === 'ArrowFunctionExpression' ||
			(decl.type === 'FunctionDeclaration' && decl.id == null)) {
			return true;
		}
		return checkTopLevelNode(decl);
	}
	if (node.type === 'FunctionDeclaration') {
		if ('__componentDeclaration' in node || '__hookDeclaration' in node) {
			return true;
		}
		if (node.id != null && (COMPONENT_NAME_PATTERN.test(node.id.name) || HOOK_NAME_PATTERN.test(node.id.name))) {
			return true;
		}
	}
	if (node.type === 'VariableDeclaration') {
		for (const decl of node.declarations) {
			if (decl.id.type === 'Identifier' && decl.init != null &&
				(decl.init.type === 'ArrowFunctionExpression' || decl.init.type === 'FunctionExpression') &&
				(COMPONENT_NAME_PATTERN.test(decl.id.name) || HOOK_NAME_PATTERN.test(decl.id.name))) {
				return true;
			}
		}
	}
	return false;
}

// plain converts a value of the compiler (locations, error options,
// events) to JSON values.
function plain(value) {
	const seen = new Set();
	const convert = (v) => {
		if (typeof v === 'symbol') {
			return {symbol: v.description ?? null};
		}
		if (typeof v === 'bigint') {
			return {bigint: String(v)};
		}
		if (typeof v === 'function') {
			return {function: v.name};
		}
		if (v === undefined) {
			return null;
		}
		if (v === null || typeof v !== 'object') {
			return v;
		}
		if (seen.has(v)) {
			return {cycle: true};
		}
		seen.add(v);
		let out;
		if (Array.isArray(v)) {
			out = v.map(convert);
		} else {
			out = {};
			for (const key of Object.keys(v)) {
				out[key] = convert(v[key]);
			}
		}
		seen.delete(v);
		return out;
	};
	return convert(value);
}

// sortedJSON is JSON.stringify(value) with the keys of every object in
// sorted order (by UTF-16 code units, as Array.prototype.sort orders
// strings). The nodes that codegen builds get their properties in a
// different order from the parser's nodes, and the order does not matter.
// As in JSON.stringify, a property whose value is undefined or a symbol
// (the compiler's GeneratedSource as a location) is left out.
function sortedJSON(value) {
	return JSON.stringify(value, (key, v) => {
		if (v === null || typeof v !== 'object' || Array.isArray(v)) {
			return v;
		}
		const out = {};
		for (const k of Object.keys(v).sort()) {
			out[k] = v[k];
		}
		return out;
	});
}

function serializeDetail(detail, code) {
	if (detail == null || typeof detail.printErrorMessage !== 'function') {
		return plain(detail);
	}
	let message;
	try {
		message = detail.printErrorMessage(code, {eslint: true});
	} catch (e) {
		message = {thrown: String(e && e.message)};
	}
	return {
		// The bundler of the build prefixes some class names with "_".
		class: detail.constructor.name.replace(/^_+/, ''),
		category: detail.category,
		severity: detail.severity,
		reason: detail.reason,
		description: detail.description ?? null,
		primaryLocation: plain(detail.primaryLocation()),
		options: plain(detail.options),
		message,
	};
}

function serializeEvent(event, code) {
	if (event instanceof Error) {
		// validateEnvironmentConfig's error, which the plugin passes to
		// logEvent as it is.
		return {kind: null, error: {class: event.constructor.name.replace(/^_+/, ''), message: event.message}};
	}
	const out = {};
	for (const key of Object.keys(event)) {
		out[key] = key === 'detail' ? serializeDetail(event.detail, code) : plain(event[key]);
	}
	return out;
}

function recordRun(c, run) {
	const code = c.code;
	const filename = c.filename;
	const userOpts = run.options[0] || {};
	const result = {
		name: c.name,
		filename,
		options: run.options,
		counters: compiler.counters(),
		compilerParser: rec.compilerParserOf(filename),
		mayContainReactCode: null,
		optionsError: null,
		parseError: null,
		thrown: null,
		functions: [],
		events: [],
	};
	let options;
	try {
		options = compiler.parsePluginOptions(rec.compilerOptions(userOpts));
	} catch (e) {
		result.optionsError = String(e && e.message);
		return result;
	}
	let fn = null;
	options.logger = {
		logEvent(eventFilename, event) {
			if (event && event.kind === 'Timing') {
				return;
			}
			result.events.push(serializeEvent(event, code));
		},
		debugLogIRs(value) {
			if (value.kind === 'debug' && value.name === 'EnvironmentConfig') {
				fn = {id: null, loc: null, passes: []};
				result.functions.push(fn);
			}
			if (fn == null) {
				fn = {id: null, loc: null, passes: []};
				result.functions.push(fn);
			}
			let text = null;
			if (value.kind === 'hir') {
				if (value.name === 'HIR') {
					fn.id = value.value.id ?? null;
					fn.loc = plain(value.value.loc);
				}
				text = compiler.printFunctionWithOutlined(value.value);
			} else if (value.kind === 'reactive') {
				text = compiler.printReactiveFunctionWithOutlined(value.value);
			} else if (value.kind === 'debug') {
				text = String(value.value);
			} else if (value.kind === 'ast') {
				try {
					text = sortedJSON(value.value);
				} catch (e) {
					text = 'sortedJSON threw: ' + String(e && e.message);
				}
			}
			fn.passes.push({kind: value.kind, name: value.name, text});
		},
	};
	try {
		options.environment = compiler.validateEnvironmentConfig(options.environment ?? {});
	} catch (e) {
		options.logger.logEvent(filename, e);
	}
	let ast;
	try {
		ast = rec.parseForCompiler(packages, filename, code);
	} catch (e) {
		result.parseError = String(e && e.message).split('\n')[0];
		return result;
	}
	result.mayContainReactCode = ast.program.body.some(checkTopLevelNode);
	try {
		packages.babelCore.transformFromAstSync(ast, code, rec.transformOptions(filename, [[compiler.default, options]]));
	} catch (e) {
		result.thrown = String(e && e.message).split('\n')[0];
	}
	return result;
}

fs.mkdirSync(outputFolder, {recursive: true});
fs.writeFileSync(path.join(outputFolder, 'recording.json'), JSON.stringify({withoutUpstreamBugs: withoutBugs, babelTypes: 'bundled'}) + '\n');
let totalBytes = 0;
for (const casesFile of args) {
	const base = path.basename(casesFile, '.json');
	const folder = path.join(outputFolder, base);
	fs.mkdirSync(folder, {recursive: true});
	const data = JSON.parse(fs.readFileSync(casesFile, 'utf8'));
	const index = [];
	data.cases.forEach((c, i) => {
		if (match != null && !String(c.name ?? '').includes(match)) {
			return;
		}
		c.runs.forEach((run, j) => {
			const result = recordRun(c, run);
			const file = `${i}.${j}.json.gz`;
			const bytes = zlib.gzipSync(JSON.stringify(result));
			fs.writeFileSync(path.join(folder, file), bytes);
			totalBytes += bytes.length;
			index.push({
				case: i,
				run: j,
				name: c.name ?? null,
				file,
				functions: result.functions.length,
				passes: result.functions.reduce((n, f) => n + f.passes.length, 0),
				events: result.events.length,
				parseError: result.parseError != null,
				thrown: result.thrown != null,
			});
		});
	});
	fs.writeFileSync(path.join(folder, 'index.json'), JSON.stringify(index, null, 1) + '\n');
	const sum = (key) => index.reduce((n, e) => n + (typeof e[key] === 'boolean' ? Number(e[key]) : e[key]), 0);
	console.log(`${base}: ${index.length} runs, ${sum('functions')} functions, ${sum('passes')} passes, ${sum('events')} events, ${sum('parseError')} parse errors, ${sum('thrown')} thrown`);
}
console.log(`${totalBytes} bytes written (compressed)`);
