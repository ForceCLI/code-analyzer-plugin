#!/usr/bin/env node
// Records the AST that the React Compiler rules of eslint-plugin-react-hooks
// 7.1.1 get for a corpus of source files, as the expected values of the
// converters' tests.
//
// The rules parse a file again for the compiler (RunReactCompiler.ts):
// a .ts or .tsx file with code analyzer's @babel/parser and
// {sourceFilename, sourceType: 'unambiguous', plugins: ['typescript',
// 'jsx']}, any other file with hermes-parser and {babel: true,
// enableExperimentalComponentSyntax: true, sourceFilename, sourceType:
// 'module'}. This script does the same for each file and records whether
// the parser accepts it (with the first line of the error otherwise) and
// the SHA-256 of the AST's canonical JSON: JSON.stringify with the keys of
// every object sorted. The comments that @babel/parser attaches to nodes
// (leadingComments, trailingComments, innerComments) are left out: the
// compiler reads only File.comments.
//
// Usage:
//   node record-babel-ast.js <node_modules folder> <output folder> [--full <folder>] <name>=<file or folder>...
//
// Every file below a folder that ends in .js, .jsx, .mjs, .cjs, .ts or
// .tsx is recorded under the name <name>/<path relative to the folder>.
// The script writes <output folder>/sources.json (name, filename and source
// of each file) and <output folder>/ast.json (name, parser, error, sha256).
// The filename given to the parser is the name. With --full, the canonical
// JSON of each AST is also written to <folder>/<name>.json, which the Go
// tests read when BABEL_AST_ORACLE names that folder, to show where an AST
// differs.
//
// The corpus of the repository has one folder per group under
// testdata/corpus: the inputs of the compiler's fixtures
// (compiler/packages/babel-plugin-react-compiler/src/__tests__/fixtures/compiler
// of facebook/react at commit 1ddff43c41147b880c22eb363e07aade5a71c5d9,
// exported with git archive) and the cases written for this package
// (testdata/cases/<group>):
//
//   node generate/record-babel-ast.js $N testdata/corpus/fixtures \
//     fixtures=$W/compiler/packages/babel-plugin-react-compiler/src/__tests__/fixtures/compiler
//   node generate/record-babel-ast.js $N testdata/corpus/hermes-cases hermes-cases=testdata/cases/hermes
//   node generate/record-babel-ast.js $N testdata/corpus/typescript-cases typescript-cases=testdata/cases/typescript

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const Module = require('node:module');

const args = process.argv.slice(2);
const nodeModules = args.shift();
const outputFolder = args.shift();
let fullFolder = null;
if (args[0] === '--full') {
	args.shift();
	fullFolder = args.shift();
}
if (!nodeModules || !outputFolder || args.length === 0) {
	console.error('usage: node record-babel-ast.js <node_modules folder> <output folder> [--full <folder>] <name>=<file or folder>...');
	process.exit(2);
}

const req = Module.createRequire(path.join(path.resolve(nodeModules), 'x.js'));
const HermesParser = req('hermes-parser');
const BabelParser = req('@babel/parser');

const extensions = new Set(['.js', '.jsx', '.mjs', '.cjs', '.ts', '.tsx']);

function collect(name, file) {
	const stat = fs.statSync(file);
	if (!stat.isDirectory()) {
		return [{name, file}];
	}
	const out = [];
	const walk = (dir, rel) => {
		for (const entry of fs.readdirSync(dir, {withFileTypes: true}).sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0))) {
			const full = path.join(dir, entry.name);
			const r = rel ? `${rel}/${entry.name}` : entry.name;
			if (entry.isDirectory()) {
				walk(full, r);
			} else if (extensions.has(path.extname(entry.name))) {
				out.push({name: `${name}/${r}`, file: full});
			}
		}
	};
	walk(file, '');
	return out;
}

function isTypeScript(filename) {
	return filename.endsWith('.ts') || filename.endsWith('.tsx');
}

// parse parses as RunReactCompiler.ts does.
function parse(filename, source) {
	if (isTypeScript(filename)) {
		return {
			parser: 'babel',
			ast: BabelParser.parse(source, {
				sourceFilename: filename,
				sourceType: 'unambiguous',
				plugins: ['typescript', 'jsx'],
			}),
		};
	}
	return {
		parser: 'hermes',
		ast: HermesParser.parse(source, {
			babel: true,
			enableExperimentalComponentSyntax: true,
			sourceFilename: filename,
			sourceType: 'module',
		}),
	};
}

const omitted = new Set(['leadingComments', 'trailingComments', 'innerComments']);

function canonical(value) {
	return JSON.stringify(value, function (key, v) {
		if (omitted.has(key)) {
			return undefined;
		}
		if (typeof v === 'bigint') {
			return {bigint: String(v)};
		}
		if (v instanceof RegExp) {
			return {regexp: String(v)};
		}
		if (v && typeof v === 'object' && !Array.isArray(v)) {
			const sorted = {};
			for (const k of Object.keys(v).sort()) {
				sorted[k] = v[k];
			}
			return sorted;
		}
		return v;
	});
}

const files = [];
for (const arg of args) {
	const eq = arg.indexOf('=');
	if (eq < 0) {
		console.error(`expected <name>=<file or folder>, got ${arg}`);
		process.exit(2);
	}
	files.push(...collect(arg.slice(0, eq), arg.slice(eq + 1)));
}

const sources = [];
const results = [];
for (const {name, file} of files) {
	const source = fs.readFileSync(file, 'utf8');
	sources.push({name, filename: name, source});
	const parser = isTypeScript(name) ? 'babel' : 'hermes';
	let result;
	try {
		const {ast} = parse(name, source);
		const json = canonical(ast);
		result = {name, parser, error: null, sha256: crypto.createHash('sha256').update(json, 'utf8').digest('hex')};
		if (fullFolder) {
			const out = path.join(fullFolder, name + '.json');
			fs.mkdirSync(path.dirname(out), {recursive: true});
			fs.writeFileSync(out, json);
		}
	} catch (e) {
		result = {name, parser, error: String(e && e.message).split('\n')[0], sha256: null};
	}
	results.push(result);
}

fs.mkdirSync(outputFolder, {recursive: true});
const lines = list => '[\n' + list.map(v => JSON.stringify(v)).join(',\n') + '\n]\n';
fs.writeFileSync(path.join(outputFolder, 'sources.json'), lines(sources));
fs.writeFileSync(path.join(outputFolder, 'ast.json'), lines(results));
const rejected = results.filter(r => r.error).length;
console.log(`${results.length} files, ${rejected} rejected`);
