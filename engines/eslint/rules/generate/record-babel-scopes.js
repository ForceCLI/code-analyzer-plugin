#!/usr/bin/env node
// Records, for a corpus of sources, the Babel scopes and bindings that the
// React Compiler of eslint-plugin-react-hooks 7.1.1 works with, and whether
// each of the three parsers involved accepts the source, as the expected
// values of the tests of the Babel layer of package reactcompiler
// (@babel/traverse's Scope, Binding and NodePath, and the rejection checks).
// The ASTs themselves are recorded by babel/generate/record-babel-ast.js of
// that package.
//
// For each source the script records:
//
//   - accept: the first line of the error of each parser, or null when it
//     accepts the source: "hermes" (hermes-parser with the rules' options),
//     "babelTypeScript" (@babel/parser with the rules' options for .ts and
//     .tsx files) and "eslint" (ESLint 9.39.5's Linter with no rules and the
//     parser and options that code analyzer gives a file of the source's
//     extension; a fatal message is its error);
//   - with the parser that the rules use for the extension (compilerParser):
//     the scopes that @babel/traverse creates when @babel/core's
//     transformFromAstSync runs with the rules' options, as the compiler
//     sees them on entering Program, or scopeError, the first line of the
//     error that Babel throws (for example "Duplicate declaration");
//   - scopes, in the order in which a traversal of the program first
//     reaches them: the block node (type, start, end), the index of the
//     parent scope, the bindings in insertion order (name, kind, start and
//     end of the identifier, type of the binding's path, constant,
//     referenced, number of references, start of each reference path,
//     type and start of each constant violation), the labels, and for the
//     program scope the names of globals and references;
//   - identifiers: every Identifier and JSXIdentifier path in traversal
//     order with its name, type, start, end, the index of its scope,
//     isReferencedIdentifier(), isBindingIdentifier(), and the index of the
//     scope of the binding that scope.getBinding(name) returns (null when
//     there is none).
//
// Usage:
//   node record-babel-scopes.js <node_modules folder> <output folder> [--rejections <file>] <group>=<source>...
//
// <source> is a source file, a folder (every .js, .jsx, .mjs, .cjs, .ts and
// .tsx file below it, named by its path relative to the folder), a list
// file "@<file>" with one path per line (named by the path), or a JSON file
// of cases (the output of extract-react-compiler-cases.js or
// extract-react-rule-cases.js; case i is named "<i>/<base name of its
// filename>", and a case without a filename with one of those extensions
// gets test.tsx for parser "typescript" and test.js otherwise).
// The parsers get the file name <ROOT>/<name> (ROOT is
// react-compiler-recording.js's).
//
// Output, for each group: <output folder>/<group>.jsonl.gz, one JSON
// object per source and line ({name, filename, source, compilerParser,
// accept, scopeError, scopes, identifiers}; gzip members of 500 lines,
// which gzip readers read as one stream), and
// <output folder>/<group>-acceptance.json, the name, compilerParser,
// accept and scopeError of every source. With --rejections, <file> gets,
// for each group, the number of sources and the name, compilerParser,
// accept and scopeError of the sources that a parser rejects or whose
// scopes Babel cannot build (package reactcompiler keeps this file for the
// compiler fixtures and the plugin's tests as
// testdata/parser-rejections.json). For the fixtures and the plugin's
// tests (see extract-react-compiler-cases.js for $N and $W; <scopes> is a
// folder outside the repository):
//
//   node record-babel-scopes.js $N <scopes> \
//     --rejections ../reactcompiler/testdata/parser-rejections.json \
//     fixtures=$W/compiler/packages/babel-plugin-react-compiler/src/__tests__/fixtures/compiler \
//     plugin-tests=../reactcompiler/testdata/plugin-tests.json
//
// The group names "fixtures" and "plugin-tests" give the sources the names
// of the cases of fixtures.json and the indexes of plugin-tests.json.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const zlib = require('node:zlib');
const rec = require('./react-compiler-recording.js');

const args = process.argv.slice(2);
const [nodeModules, outputFolder] = args.splice(0, 2);
let rejectionsFile = null;
if (args[0] === '--rejections') {
	args.shift();
	rejectionsFile = args.shift();
}
const groups = args;
if (!nodeModules || !outputFolder || !groups.length || (rejectionsFile !== null && !rejectionsFile)) {
	console.error('usage: node record-babel-scopes.js <node_modules folder> <output folder> [--rejections <file>] <group>=<source>...');
	process.exit(2);
}

const packages = rec.installed(nodeModules);
const {Linter} = packages.eslintApi;

function sourcesOf(spec) {
	if (spec.startsWith('@')) {
		return fs.readFileSync(spec.slice(1), 'utf8').split('\n').filter(Boolean).map((file) => ({
			name: file.replace(/^\/+/, ''),
			read: () => fs.readFileSync(file, 'utf8'),
		}));
	}
	if (spec.endsWith('.json')) {
		const data = JSON.parse(fs.readFileSync(spec, 'utf8'));
		const cases = Array.isArray(data) ? data : data.cases;
		if (!Array.isArray(cases)) {
			throw new Error(`${spec} is not a file of cases`);
		}
		return cases.map((c, i) => {
			const named = c.filename && /\.(js|jsx|mjs|cjs|ts|tsx)$/.test(c.filename);
			const base = named ? path.basename(c.filename) : c.parser === 'typescript' ? 'test.tsx' : 'test.js';
			return {name: `${i}/${base}`, read: () => c.code};
		});
	}
	const root = path.resolve(spec);
	const isFolder = fs.statSync(root).isDirectory();
	return rec.listSources(root).map((name) => ({
		name,
		read: () => fs.readFileSync(isFolder ? path.join(root, name) : root, 'utf8'),
	}));
}

const firstLine = (e) => String(e && e.message).split('\n')[0];

function acceptance(filename, source) {
	const accept = {hermes: null, babelTypeScript: null, eslint: null};
	try {
		packages.hermesParser.parse(source, {babel: true, enableExperimentalComponentSyntax: true, sourceFilename: filename, sourceType: 'module'});
	} catch (e) {
		accept.hermes = firstLine(e);
	}
	try {
		packages.babelParser.parse(source, {sourceFilename: filename, sourceType: 'unambiguous', plugins: ['typescript', 'jsx']});
	} catch (e) {
		accept.babelTypeScript = firstLine(e);
	}
	const linter = new Linter({cwd: rec.ROOT});
	let messages;
	try {
		messages = linter.verify(source, [
			// Sources of the corpus can be below node_modules, which ESLint
			// ignores by default.
			{ignores: ['!**/node_modules/']},
			{
				files: ['**/*', '**/*.*'],
				languageOptions: rec.eslintLanguageOptions(packages, filename).languageOptions,
				linterOptions: {reportUnusedDisableDirectives: 'off'},
			},
		], filename);
	} catch (e) {
		accept.eslint = firstLine(e);
		return accept;
	}
	const fatal = messages.find((m) => m.fatal);
	if (fatal) {
		accept.eslint = fatal.message;
	} else {
		const notLinted = messages.find((m) => m.ruleId === null && /^(No matching configuration|File ignored)/.test(m.message));
		if (notLinted) {
			throw new Error(`${filename}: ESLint did not lint the source: ${notLinted.message}`);
		}
	}
	return accept;
}

const span = (node) => ({type: node.type, start: node.start ?? null, end: node.end ?? null});

function recordScopes(programPath) {
	const scopes = [];
	const index = new Map();
	const indexOf = (scope) => {
		if (!index.has(scope)) {
			index.set(scope, scopes.length);
			scopes.push(scope);
		}
		return index.get(scope);
	};
	indexOf(programPath.scope);
	const identifiers = [];
	programPath.traverse({
		enter(p) {
			const scope = indexOf(p.scope);
			if (p.isIdentifier() || p.isJSXIdentifier()) {
				const binding = p.scope.getBinding(p.node.name);
				identifiers.push({
					name: p.node.name,
					type: p.node.type,
					start: p.node.start ?? null,
					end: p.node.end ?? null,
					scope,
					referenced: p.isReferencedIdentifier(),
					binding: p.isBindingIdentifier(),
					resolved: binding ? indexOf(binding.scope) : null,
				});
			}
		},
	});
	const out = scopes.map((scope) => {
		const s = {
			block: span(scope.block),
			parent: scope.parent ? indexOf(scope.parent) : null,
			bindings: Object.entries(scope.bindings).map(([name, b]) => ({
				name,
				kind: b.kind,
				start: b.identifier.start ?? null,
				end: b.identifier.end ?? null,
				path: b.path.node.type,
				constant: b.constant,
				referenced: b.referenced,
				references: b.references,
				referencePaths: b.referencePaths.map((r) => r.node.start ?? null),
				constantViolations: b.constantViolations.map((v) => ({type: v.node.type, start: v.node.start ?? null})),
			})),
			labels: scope.labels ? [...scope.labels.keys()] : [],
		};
		if (scope.path.isProgram()) {
			s.globals = Object.keys(scope.globals || {});
			s.references = Object.keys(scope.references || {});
		}
		return s;
	});
	return {scopes: out, identifiers};
}

function recordSource(name, source) {
	const filename = rec.ROOT + '/' + name;
	const result = {
		name,
		filename,
		source,
		compilerParser: rec.compilerParserOf(filename),
		accept: acceptance(filename, source),
		scopeError: null,
		scopes: null,
		identifiers: null,
	};
	const compilerError = result.compilerParser === 'babel' ? result.accept.babelTypeScript : result.accept.hermes;
	if (compilerError != null) {
		return result;
	}
	let ast;
	try {
		ast = rec.parseForCompiler(packages, filename, source);
	} catch (e) {
		result.scopeError = firstLine(e);
		return result;
	}
	const recorder = () => ({
		visitor: {
			Program(p) {
				Object.assign(result, recordScopes(p));
			},
		},
	});
	try {
		packages.babelCore.transformFromAstSync(ast, source, rec.transformOptions(filename, [recorder]));
	} catch (e) {
		result.scopeError = firstLine(e);
	}
	return result;
}

fs.mkdirSync(outputFolder, {recursive: true});
const rejections = {};
for (const spec of groups) {
	const eq = spec.indexOf('=');
	if (eq <= 0) {
		console.error(`expected <group>=<source>, got ${spec}`);
		process.exit(2);
	}
	const group = spec.slice(0, eq);
	const sources = sourcesOf(spec.slice(eq + 1));
	const jsonl = path.join(outputFolder, group + '.jsonl.gz');
	fs.writeFileSync(jsonl, '');
	const summary = [];
	let lines = [];
	const flush = () => {
		if (lines.length) {
			fs.appendFileSync(jsonl, zlib.gzipSync(lines.join('')));
			lines = [];
		}
	};
	for (const {name, read} of sources) {
		let source;
		try {
			source = read();
		} catch (e) {
			console.error(`${name}: ${firstLine(e)}`);
			continue;
		}
		const result = recordSource(name, source);
		lines.push(JSON.stringify(result) + '\n');
		if (lines.length === 500) {
			flush();
		}
		summary.push({name, compilerParser: result.compilerParser, accept: result.accept, scopeError: result.scopeError});
	}
	flush();
	fs.writeFileSync(path.join(outputFolder, group + '-acceptance.json'), JSON.stringify(summary, null, 1) + '\n');
	rejections[group] = {
		sources: summary.length,
		rejected: summary.filter((s) => s.scopeError != null || Object.values(s.accept).some((e) => e != null)),
	};
	const count = (f) => summary.filter(f).length;
	console.log(JSON.stringify({
		group,
		sources: summary.length,
		hermesRejects: count((s) => s.accept.hermes != null),
		babelTypeScriptRejects: count((s) => s.accept.babelTypeScript != null),
		eslintRejects: count((s) => s.accept.eslint != null),
		compilerParserRejects: count((s) => (s.compilerParser === 'babel' ? s.accept.babelTypeScript : s.accept.hermes) != null),
		scopeErrors: count((s) => s.scopeError != null),
	}));
}
if (rejectionsFile) {
	fs.writeFileSync(rejectionsFile, JSON.stringify(rejections, null, 1) + '\n');
}
