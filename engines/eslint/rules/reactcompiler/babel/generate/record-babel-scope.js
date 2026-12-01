#!/usr/bin/env node
// Records the scopes that @babel/traverse 7.29.7 builds for the corpus of
// this package, as the React Compiler sees them, as the expected values of
// the tests of the traverse port (scope_test.go).
//
// Each file is parsed as record-babel-ast.js parses it and given to
// @babel/core's transformFromAstSync with the options of the plugin
// (RunReactCompiler.ts) and one plugin whose Program enter visitor runs
// where the React Compiler's visitor runs: after @babel/core's File has
// crawled the program scope. The visitor writes a dump (see dump below):
//
//   - every scope that a traversal of the program reaches, in the order in
//     which it is first reached, with its block, its bindings (kind,
//     identifier, references, reference paths, constant, constant
//     violations), labels, globals, uids and references;
//   - for every Identifier and JSXIdentifier path, isReferencedIdentifier
//     and isBindingIdentifier;
//   - the calls of a visitor with node types, aliases, virtual types, "|"
//     keys, enter and exit functions and skip, with what some path and
//     scope methods return in them (trace below);
//   - the results of fixed operations: generateUid and
//     generateUidIdentifier on the program scope and on the first function
//     scope, and the rename of the first binding of that function scope to
//     <name>_0, as HIRBuilder.resolveIdentifier renames, with the SHA-256 of
//     the AST after the rename;
//   - the results of the operations that a file of testdata/scope/cases
//     asks for in comments: "@rename <scope index> <old> <new>" and
//     "@uid <scope index> <name>".
//
// When @babel/core throws (Babel's scope crawl rejects duplicate
// declarations), the dump is the first line of the error without the
// filename that @babel/core puts in front.
//
// Usage:
//   node generate/record-babel-scope.js <node_modules folder> [--full <folder>]
//
// The corpus is every testdata/corpus/<group>/sources.json and the files of
// testdata/scope/cases (group "scope-cases"). The script writes
// testdata/scope/<group>.json: the name and the SHA-256 of the canonical
// JSON of the dump of each file. With --full, it also writes
// <folder>/<name>.scope.json (the dump) and <folder>/<name>.json (the
// canonical AST, as record-babel-ast.js --full writes it), which the Go
// tests read when BABEL_SCOPE_ORACLE and BABEL_AST_ORACLE name the folder.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const Module = require('node:module');

const args = process.argv.slice(2);
const nodeModules = args.shift();
let fullFolder = null;
if (args[0] === '--full') {
	args.shift();
	fullFolder = args.shift();
}
if (!nodeModules || args.length !== 0) {
	console.error('usage: node record-babel-scope.js <node_modules folder> [--full <folder>]');
	process.exit(2);
}

const packageDir = path.join(__dirname, '..');
const req = Module.createRequire(path.join(path.resolve(nodeModules), 'x.js'));
const HermesParser = req('hermes-parser');
const BabelParser = req('@babel/parser');
const babel = req('@babel/core');

function isTypeScript(filename) {
	return filename.endsWith('.ts') || filename.endsWith('.tsx');
}

function parse(filename, source) {
	if (isTypeScript(filename)) {
		return BabelParser.parse(source, {
			sourceFilename: filename,
			sourceType: 'unambiguous',
			plugins: ['typescript', 'jsx'],
		});
	}
	return HermesParser.parse(source, {
		babel: true,
		enableExperimentalComponentSyntax: true,
		sourceFilename: filename,
		sourceType: 'module',
	});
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

function sha256(text) {
	return crypto.createHash('sha256').update(text, 'utf8').digest('hex');
}

function start(p) {
	return p.node ? p.node.start : null;
}

function dumpScope(scope) {
	const bindings = [];
	for (const name of Object.keys(scope.bindings)) {
		const b = scope.bindings[name];
		if (!b) {
			bindings.push([name, null]);
			continue;
		}
		bindings.push([
			name,
			b.kind,
			b.identifier.start,
			b.identifier.end,
			b.references,
			b.referencePaths.map(start),
			b.constant,
			b.constantViolations.map(start),
			b.path.type,
			b.scope === scope,
		]);
	}
	return {
		block: scope.block.type,
		start: scope.block.start,
		end: scope.block.end,
		bindings,
		labels: [...scope.labels.keys()],
		globals: Object.keys(scope.globals),
		uids: Object.keys(scope.uids).filter(k => scope.uids[k]),
		references: Object.keys(scope.references).filter(k => scope.references[k]),
	};
}

// collect walks the program as the compiler's traversals do and returns the
// scopes in the order in which they are first reached, and the identifiers.
function collect(program) {
	const scopes = [program.scope];
	const idents = [];
	program.traverse({
		enter(p) {
			if (p.scope && !scopes.includes(p.scope)) {
				scopes.push(p.scope);
			}
			if (p.isIdentifier() || p.isJSXIdentifier()) {
				idents.push([p.node.start, p.node.type, p.isReferencedIdentifier(), p.isBindingIdentifier()]);
			}
		},
	});
	return {scopes, idents};
}

function directives(source) {
	const ops = [];
	const re = /@(rename|uid)\s+([^\n*]*)/g;
	let m;
	while ((m = re.exec(source))) {
		ops.push([m[1], ...m[2].trim().split(/\s+/)]);
	}
	return ops;
}

// trace runs a visitor with node types, aliases, virtual types, "|" keys,
// enter and exit functions and skip, as the compiler's visitors use them,
// and records the calls and what some path and scope methods return.
function trace(program) {
	const out = [];
	const s = p => (p && p.node ? p.node.start : null);
	program.traverse({
		Function: {
			enter(p) {
				out.push(['F>', s(p), p.node.type, s(p.getFunctionParent()), p.scope.getFunctionParent() ? p.scope.getFunctionParent().block.start : null]);
			},
			exit(p) {
				out.push(['F<', s(p)]);
			},
		},
		ClassDeclaration(p) {
			out.push(['C', s(p)]);
			p.skip();
		},
		TSTypeAnnotation(p) {
			p.skip();
		},
		TypeAnnotation(p) {
			p.skip();
		},
		Expression(p) {
			out.push(['E', s(p), p.node.type, p.isReferencedIdentifier()]);
		},
		ReferencedIdentifier(p) {
			const b = p.scope.getBinding(p.node.name);
			out.push(['R', s(p), p.node.name, b ? b.identifier.start : null, b ? b.kind : null, p.scope.hasBinding(p.node.name), p.scope.hasGlobal(p.node.name), p.scope.hasReference(p.node.name)]);
		},
		'JSXElement|JSXFragment'(p) {
			out.push(['J', s(p)]);
		},
		JSX: {
			exit(p) {
				out.push(['X', s(p), p.node.type]);
			},
		},
		Scope(p) {
			out.push(['S', s(p), Object.keys(p.scope.bindings).length]);
		},
		CallExpression(p) {
			const callee = p.get('callee');
			const first = p.node.arguments.length ? p.get('arguments.0') : null;
			let stmt = null;
			try {
				stmt = s(p.getStatementParent());
			} catch (e) {
				stmt = String(e.message);
			}
			out.push(['call', s(p), callee.isExpression(), callee.isIdentifier(), first ? first.node.type : null, s(p.findParent(x => x.isStatement())), stmt, p.parentPath.type, p.key, p.listKey === null ? null : p.listKey]);
		},
		AssignmentExpression(p) {
			const left = p.get('left');
			out.push(['A', s(p), left.isLVal(), Object.keys(p.getAssignmentIdentifiers())]);
		},
		VariableDeclarator(p) {
			out.push(['V', s(p), Object.keys(p.getBindingIdentifiers()), Object.keys(p.getOuterBindingIdentifiers())]);
		},
	});
	return out;
}

function dump(program, source, file) {
	const {scopes, idents} = collect(program);
	const result = {
		scopes: scopes.map(dumpScope),
		idents,
		trace: trace(program),
	};
	const ops = [];
	const programScope = program.scope;
	const fnScope = scopes.find(s => s.path.isFunction()) || programScope;
	ops.push(['uid', programScope.generateUid('temp')]);
	ops.push(['uid', programScope.generateUid('temp')]);
	ops.push(['uid', fnScope.generateUid('t')]);
	ops.push(['uid', fnScope.generateUid()]);
	ops.push(['uid', fnScope.generateUid('_foo12')]);
	ops.push(['uidIdentifier', fnScope.generateUidIdentifier('$').name]);
	ops.push(['uid', programScope.generateUid('Component')]);
	if (fnScope !== programScope) {
		const name = Object.keys(fnScope.bindings).find(n => fnScope.bindings[n]);
		if (name) {
			fnScope.rename(name, name + '_0');
			ops.push(['rename', name, sha256(canonical(file.ast)), Object.keys(fnScope.bindings), fnScope.hasBinding(name + '_0'), programScope.hasReference(name + '_0')]);
		}
	}
	for (const [op, ...rest] of directives(source)) {
		const scope = scopes[Number(rest[0])];
		if (op === 'uid') {
			ops.push(['uid', scope.generateUid(rest[1])]);
		} else {
			scope.rename(rest[1], rest[2]);
			ops.push(['rename', rest[1], sha256(canonical(file.ast)), Object.keys(scope.bindings)]);
		}
	}
	result.ops = ops;
	result.after = collect(program).scopes.map(dumpScope);
	return result;
}

function record(name, source) {
	let out = null;
	let ast;
	try {
		ast = parse(name, source);
	} catch (e) {
		return {name, sha256: null, parseError: true};
	}
	const astJSON = canonical(ast);
	try {
		babel.transformFromAstSync(ast, source, {
			filename: name,
			highlightCode: false,
			retainLines: true,
			sourceType: 'module',
			configFile: false,
			babelrc: false,
			plugins: [
				function () {
					return {
						visitor: {
							Program(program, pass) {
								out = dump(program, source, pass.file);
							},
						},
					};
				},
			],
		});
	} catch (e) {
		let message = String(e && e.message).split('\n')[0];
		if (message.startsWith(name + ': ')) {
			message = message.slice(name.length + 2);
		}
		out = {error: message};
	}
	const text = canonical(out);
	if (fullFolder) {
		const file = path.join(fullFolder, name);
		fs.mkdirSync(path.dirname(file), {recursive: true});
		fs.writeFileSync(file + '.scope.json', text);
		fs.writeFileSync(file + '.json', astJSON);
	}
	return {name, sha256: sha256(text)};
}

const groups = new Map();
for (const group of fs.readdirSync(path.join(packageDir, 'testdata/corpus')).sort()) {
	const file = path.join(packageDir, 'testdata/corpus', group, 'sources.json');
	if (fs.existsSync(file)) {
		groups.set(group, JSON.parse(fs.readFileSync(file, 'utf8')));
	}
}
const casesDir = path.join(packageDir, 'testdata/scope/cases');
groups.set('scope-cases', fs.readdirSync(casesDir).sort().map(f => ({
	name: `scope-cases/${f}`,
	filename: `scope-cases/${f}`,
	source: fs.readFileSync(path.join(casesDir, f), 'utf8'),
})));

for (const [group, sources] of groups) {
	const results = sources.map(s => record(s.name, s.source));
	const text = '[\n' + results.map(r => JSON.stringify(r)).join(',\n') + '\n]\n';
	fs.writeFileSync(path.join(packageDir, 'testdata/scope', group + '.json'), text);
	console.log(`${group}: ${results.length} files, ${results.filter(r => !r.sha256).length} not parsed`);
}
