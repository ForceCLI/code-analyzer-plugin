#!/usr/bin/env node
// Records the results of the @babel/types functions that the package ports,
// from the copies of @babel/types that the React Compiler rules use (see
// babel-types-load.js), as the expected values of the Go tests:
//
//   - builders.json: calls of the builders that the compiler's codegen uses
//     (with the bundled copy; Identifier and a few others also with code
//     analyzer's copy, which @babel/traverse calls), each with a valid
//     baseline of arguments and with each argument replaced by each value
//     of a pool, with the node built or the error thrown; and calls of
//     t.templateElement({raw}) for raw texts with every kind of escape;
//   - validate.json: t.validate(node, key, value) for the fields whose
//     validators are written by hand in @babel/types;
//   - identifiers.json: isValidIdentifier(name) and
//     isValidIdentifier(name, false) of the bundled copy, and toIdentifier
//     of both copies, for a list of names;
//   - equivalent.json: isNodesEquivalent of the bundled copy for every pair
//     of a list of expressions;
//   - helpers.json: isReferenced, isBinding and isScope for every node of
//     a list of programs with its parent and grandparent, and
//     getBindingIdentifiers for every node, with code analyzer's copy.
//
// Values that JSON cannot hold are written as {"$undefined": true} and
// {"$number": "NaN"} (or "Infinity", "-Infinity").
//
// Usage:
//   node record-babel-types-cases.js <node_modules folder> <output folder>

'use strict';

const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');
const {loadInstalled, loadBundled} = require('./babel-types-load.js');

const [nodeModules, outputFolder] = process.argv.slice(2);
if (!nodeModules || !outputFolder) {
	console.error('usage: node record-babel-types-cases.js <node_modules folder> <output folder>');
	process.exit(2);
}

const installed = loadInstalled(nodeModules);
const bundled = loadBundled(nodeModules);
const babelParser = Module.createRequire(path.join(path.resolve(nodeModules), 'x.js'))('@babel/parser');

const UNDEFINED = {$undefined: true};

function encode(v) {
	if (v === undefined) {
		return UNDEFINED;
	}
	if (typeof v === 'number' && !Number.isFinite(v)) {
		return {$number: String(v)};
	}
	if (Array.isArray(v)) {
		return v.map(encode);
	}
	if (v && typeof v === 'object') {
		const out = {};
		for (const k of Object.keys(v)) {
			if (v[k] !== undefined) {
				out[k] = encode(v[k]);
			}
		}
		return out;
	}
	return v;
}

function decode(v) {
	if (Array.isArray(v)) {
		return v.map(decode);
	}
	if (v && typeof v === 'object') {
		if (v.$undefined) {
			return undefined;
		}
		if ('$number' in v) {
			return Number(v.$number);
		}
		const out = {};
		for (const k of Object.keys(v)) {
			out[k] = decode(v[k]);
		}
		return out;
	}
	return v;
}

// fresh returns a deep copy, so that a builder that changes its arguments
// (templateElement sets value.cooked) does not change the pool.
function fresh(v) {
	return decode(JSON.parse(JSON.stringify(encode(v))));
}

function run(fn) {
	try {
		return {result: JSON.parse(JSON.stringify(fn())), error: null};
	} catch (e) {
		return {result: null, error: {class: e.constructor.name, message: e.message}};
	}
}

// The builders that CodegenReactiveFunction.ts calls (CHECKLIST.md,
// finding 4), and those that Program.ts, Imports.ts and Gating.ts call.
const codegenBuilders = [
	'Directive', 'DirectiveLiteral', 'ExportDefaultDeclaration', 'FunctionDeclaration', 'ImportDeclaration', 'ImportSpecifier',
	'ArrayExpression', 'ArrayPattern', 'ArrowFunctionExpression', 'AssignmentExpression', 'AwaitExpression',
	'BinaryExpression', 'BlockStatement', 'BooleanLiteral', 'CallExpression', 'CatchClause',
	'ConditionalExpression', 'DebuggerStatement', 'DoWhileStatement', 'EmptyStatement', 'ExpressionStatement',
	'ForInStatement', 'ForOfStatement', 'ForStatement', 'FunctionExpression', 'Identifier', 'IfStatement',
	'JSXAttribute', 'JSXClosingElement', 'JSXClosingFragment', 'JSXElement', 'JSXExpressionContainer',
	'JSXFragment', 'JSXIdentifier', 'JSXMemberExpression', 'JSXNamespacedName', 'JSXOpeningElement',
	'JSXOpeningFragment', 'JSXSpreadAttribute', 'JSXText', 'LabeledStatement', 'LogicalExpression',
	'MemberExpression', 'MetaProperty', 'NewExpression', 'NullLiteral', 'NumericLiteral', 'ObjectExpression',
	'ObjectMethod', 'ObjectPattern', 'ObjectProperty', 'OptionalCallExpression', 'OptionalMemberExpression',
	'RegExpLiteral', 'RestElement', 'ReturnStatement', 'SequenceExpression', 'SpreadElement', 'StringLiteral',
	'SwitchCase', 'SwitchStatement', 'TaggedTemplateExpression', 'TemplateElement', 'TemplateLiteral',
	'ThrowStatement', 'TryStatement', 'TSAsExpression', 'TSSatisfiesExpression', 'TypeAnnotation',
	'TypeCastExpression', 'TypeParameterInstantiation', 'UnaryExpression', 'UpdateExpression',
	'VariableDeclaration', 'VariableDeclarator', 'WhileStatement',
];

const installedBuilders = ['Identifier', 'MemberExpression', 'StringLiteral', 'NumericLiteral', 'CallExpression', 'TemplateElement', 'TemplateLiteral', 'ObjectProperty', 'BinaryExpression', 'ArrowFunctionExpression'];

function builderOf(t, type) {
	for (const name of Object.keys(t)) {
		const fn = t[name];
		if (typeof fn !== 'function' || !/^[a-z_]/.test(name)) {
			continue;
		}
		const src = fn.toString();
		if (new RegExp(`type: "${type}"[,\\s]`).test(src) && !/deprecationWarning|console\.trace/.test(src)) {
			return fn;
		}
	}
	throw new Error(`no builder for ${type}`);
}

function pool(t) {
	const id = t.identifier('a');
	const str = t.stringLiteral('s');
	const num = t.numericLiteral(1);
	const call = t.callExpression(t.identifier('f'), []);
	const block = t.blockStatement([]);
	const tel = t.templateElement({raw: 'q', cooked: 'q'}, true);
	return [
		undefined, null, true, false, 'x', '=', '+=', '-', '+', 'in', '!', '++', '||', 'var', 'const', 'let', 'method', 'get',
		'meta', 'g', 1, 0, -1, 1.5, NaN, Infinity,
		[], [id], [null], [str], [id, call], [t.spreadElement(id)], [t.restElement(id)], [block], [t.emptyStatement()],
		[t.jsxText('t')], [t.jsxAttribute(t.jsxIdentifier('p'))], [t.switchCase(null, [])], [tel], [t.objectProperty(id, num)],
		[t.variableDeclarator(id)], [t.anyTypeAnnotation()], [t.tsAnyKeyword()],
		id, str, num, call, block, t.privateName(id), t.memberExpression(id, id), t.expressionStatement(call),
		t.objectPattern([]), t.arrayPattern([]), t.assignmentPattern(id, num), t.restElement(id), t.spreadElement(id),
		t.jsxIdentifier('div'), t.jsxText('t'), t.jsxExpressionContainer(id), t.jsxEmptyExpression(),
		t.jsxOpeningElement(t.jsxIdentifier('div'), []), t.jsxClosingElement(t.jsxIdentifier('div')),
		t.jsxOpeningFragment(), t.jsxClosingFragment(), t.jsxNamespacedName(t.jsxIdentifier('a'), t.jsxIdentifier('b')),
		tel, t.templateLiteral([tel], []), t.typeAnnotation(t.anyTypeAnnotation()), t.tsAnyKeyword(), t.anyTypeAnnotation(),
		t.variableDeclaration('let', []), t.catchClause(null, block), t.typeParameterInstantiation([]),
		t.unaryExpression('-', num), t.super(), t.emptyStatement(), t.directiveLiteral('use strict'),
		[t.directive(t.directiveLiteral('use strict'))], [t.importSpecifier(id, id)], t.functionDeclaration(id, [], block),
		{}, {raw: 'r'}, {raw: 'r', cooked: 'r'},
	];
}

// result describes the outcome of a call: the JSON of the value built,
// or, when that is long, its SHA-256, or the error thrown.
function result(r) {
	if (r.error) {
		return {error: r.error};
	}
	const json = JSON.stringify(r.result);
	if (json.length <= 200) {
		return {json};
	}
	return {sha256: crypto.createHash('sha256').update(json, 'utf8').digest('hex')};
}

// recordBuilders writes the pool of argument values of each table once;
// a case gives its arguments as indices into the pool.
function recordBuilders() {
	const out = {pools: {}, cases: []};
	const tables = [['Bundled', bundled, codegenBuilders], ['Installed', installed, installedBuilders]];
	for (const [tableName, t, types] of tables) {
		const values = pool(t);
		out.pools[tableName] = values.map(encode);
		for (const type of types) {
			const fn = builderOf(t, type);
			const nparams = t.BUILDER_KEYS[type].length;
			// A baseline of valid arguments: for each parameter in turn, the
			// first value of the pool with which the call throws no error
			// about that parameter.
			const baseline = [];
			if (type === 'TemplateLiteral') {
				// One quasi more than expressions.
				baseline.push(values.findIndex(v => Array.isArray(v) && v.length === 1 && v[0] && v[0].type === 'TemplateElement'));
			}
			for (let i = baseline.length; i < nparams; i++) {
				const key = t.BUILDER_KEYS[type][i];
				let chosen = -1;
				for (let vi = 0; vi < values.length; vi++) {
					const args = fresh([...baseline, vi].map(x => values[x]));
					const r = run(() => fn(...args));
					if (!r.error || !(r.error.message.startsWith(`Property ${key} `) || r.error.message.startsWith(`Property ${key}[`) || r.error.message.includes('quasis should be') || r.error.message === 'Invalid raw' || r.error.message.startsWith('Cannot read'))) {
						chosen = vi;
						break;
					}
				}
				if (chosen < 0) {
					throw new Error(`${tableName} ${type}: no valid value for ${key}`);
				}
				baseline.push(chosen);
			}
			const add = args => {
				const r = run(() => fn(...fresh(args.map(x => values[x]))));
				out.cases.push({table: tableName, builder: type, args, ...result(r)});
			};
			add(baseline);
			add([]);
			for (let i = 0; i < nparams; i++) {
				for (let vi = 0; vi < values.length; vi++) {
					const args = baseline.slice();
					args[i] = vi;
					add(args);
				}
			}
		}
	}
	// Raw texts of template elements.
	const raws = [
		'a', '', 'a\\nb', '\\x4', '\\x41', '\\xG1', '\\u{1F600}', '\\u{110000}', '\\u{10FFFF}', '\\u00', '\\u0041', '\\u{',
		'\\u{}', '\\u{_1}', '\\u{1_0}', '\\x_1', '\\u00_1', '\\01', '\\0', '\\08', '\\09', '\\0a', '\\8', '\\9', '\\7', '\\377',
		'\\400', '\\1234', '\\', 'a\\', '`', 'a`b', '${', 'a${b', 'a$b', '$', 'a\r\nb', 'a\rb', 'a\nb', '\\\r\nb', '\\\rb',
		'\\\nb', '\\u2028', 'a\u2028b', '\\\u2028', '\\ud800', '\\uD83D\\uDE00', '\\t\\b\\v\\f\\r\\n', '\\q', '\\"', "\\'",
		'\\`', '\\$', '\\{', '\\\\', '😀', '\ud800', 'é\\xe9', '\\u{0}', '\\u{00000041}',
	];
	out.templateElements = [];
	for (const [tableName, t] of [['Bundled', bundled], ['Installed', installed]]) {
		for (const raw of raws) {
			const r = run(() => t.templateElement({raw}));
			out.templateElements.push({table: tableName, raw: encode(raw), ...(r.error ? {error: r.error} : {json: JSON.stringify(r.result)})});
		}
	}
	return out;
}

function recordValidate() {
	const cases = [];
	for (const [tableName, t] of [['Bundled', bundled], ['Installed', installed]]) {
		const values = pool(t);
		const customs = [];
		for (const type of Object.keys(t.NODE_FIELDS)) {
			for (const field of Object.keys(t.NODE_FIELDS[type])) {
				const v = t.NODE_FIELDS[type][field].validate;
				const walk = f => {
					if (!f) {
						return false;
					}
					if (f.chainOf) {
						return f.chainOf.some(walk);
					}
					const src = f.toString();
					return /node\.computed \? computed : normal|node\.operator === "in"|quasis\.length|unaryOperator\(|NumericLiterals must be|templateElementCookedValidator/.test(src);
				};
				if (walk(v)) {
					customs.push([type, field]);
				}
			}
		}
		const tel = t.templateElement({raw: 'q'}, true);
		// The node properties that each custom validator reads.
		const nodeVariants = (type, field) => {
			if (type === 'BinaryExpression') {
				return [{type, operator: 'in'}, {type, operator: '+'}];
			}
			if (field === 'expressions' || field === 'types') {
				return [{type, quasis: [tel]}, {type, quasis: [tel, tel]}];
			}
			if (field === 'key' || field === 'property') {
				return [{type, computed: false}, {type, computed: true}];
			}
			return [{type}];
		};
		for (const [type, field] of customs) {
			for (const node of nodeVariants(type, field)) {
				for (let vi = 0; vi < values.length; vi++) {
					const n = fresh(node);
					const val = fresh(values[vi]);
					const r = run(() => {
						t.validate(n, field, val);
						// The TemplateElement validator sets value.cooked.
						return val && val.cooked !== undefined ? val.cooked : null;
					});
					cases.push({table: tableName, node: encode(node), key: field, value: vi, ...(r.error ? {error: r.error} : {cooked: r.result})});
				}
			}
		}
	}
	return cases;
}

function recordIdentifiers() {
	const names = [
		'', 'a', 'A', '_', '$', 'a1', '1a', 'a-b', 'a b', 'break', 'case', 'class', 'const', 'let', 'static', 'yield',
		'await', 'enum', 'eval', 'arguments', 'implements', 'interface', 'package', 'private', 'protected', 'public',
		'null', 'true', 'false', 'undefined', 'NaN', 'async', 'of', 'get', 'set', 'this', 'super', 'import', 'export',
		'typeof', 'void', 'delete', 'in', 'instanceof', 'new', 'with', 'debugger', 'é', 'aé', 'ℵ', 'a‌', '‌',
		'a‍', 'ǅ', 'Ⅻ', '〇', 'a·', '·', 'à', '̀', '𐐀', 'a𐐀', '𝑥', '\ud835', 'a\ud835', '\udc00',
		'a𝑥', '😀', 'a😀', '\\u0061', 'a\\u0062', 'ab-cd', '-a', '--x', '9lives', 'foo bar baz', 'π', 'ⴧ',
		'ᢨ', 'ꟊ', 'ࡰ', '\u{11F00}', '\u{1E4D0}', '\u{31350}', 'x\u{E0100}', '\u{2EBF0}', 'a\u{1E4EC}', 'ß', 'aßb', 'a-ß',
		'a-ﬀ', 'x-ŉ', 'x-ǰ', 'a-𐐨', 'a_b', 'my-component', 'use-state', '0', '00x', 'x-1', 'a b', 'a\tb', 'a-İ',
	];
	return names.map(name => ({
		name,
		valid: bundled.isValidIdentifier(name),
		validName: bundled.isValidIdentifier(name, false),
		toIdentifierBundled: bundled.toIdentifier(name),
		toIdentifierInstalled: installed.toIdentifier(name),
		validInstalled: installed.isValidIdentifier(name),
	}));
}

function parseExpression(code) {
	const ast = babelParser.parse(`(${code});`, {sourceType: 'module', plugins: ['jsx', 'typescript']});
	return JSON.parse(JSON.stringify(ast.program.body[0].expression, (k, v) => (['leadingComments', 'trailingComments', 'innerComments', 'loc', 'start', 'end', 'extra'].includes(k) ? undefined : v)));
}

function recordEquivalent() {
	const sources = [
		'a', 'a', 'b', 'a.b', 'a.b', 'a[b]', 'a["b"]', 'a?.b', 'a?.[b]', 'f(x)', 'f(x)', 'f(x, y)', 'f(...x)', 'new f(x)',
		'1', '1.0', '2', "'a'", '"a"', '`a${b}`', '`a${b}`', '`a${c}`', '`b${b}`', '/a/g', '/a/i', '/a/g', 'x => x',
		'(x) => x', 'async x => x', 'function () {}', 'function f() {}', '({a})', '({a: a})', '({["a"]: a})', '({a() {}})',
		'[1, , 2]', '[1, 2]', '[1, null, 2]', 'a = 1', 'a += 1', '-a', '!a', 'a++', '++a', '<div/>', '<div></div>',
		'<div a="b"/>', '<div a={b}/>', '<>x</>', 'null', 'true', 'false', 'this', 'a ? b : c', 'a, b', 'a as T', 'a as U',
		'1n', '1n', 'a || b', 'a && b', 'a ?? b', 'typeof a', 'void 0', 'import.meta', '`\\u0041`', '`A`',
	];
	const nodes = sources.map(parseExpression);
	const results = [];
	for (let i = 0; i < nodes.length; i++) {
		const row = [];
		for (let j = 0; j < nodes.length; j++) {
			row.push(bundled.isNodesEquivalent(fresh(nodes[i]), fresh(nodes[j])));
		}
		results.push(row);
	}
	const extra = [
		[null, null], [null, undefined], [1, 1], ['a', 'a'], [NaN, NaN], [nodes[0], null], [1, '1'],
	].map(([a, b]) => ({a: encode(a), b: encode(b), result: bundled.isNodesEquivalent(a, b)}));
	return {sources, nodes, results, extra};
}

function recordHelpers() {
	const programs = [
		'var a = b, {c, d: [e, ...f], g = h} = i; let j; const k = l;',
		'function f(a, {b, c: d}, [e], ...g) { return a + b; } f.x; f[y]; f?.z; f?.[w];',
		'class C extends D { m() {} [n]() {} #p = q; static r = s; get t() {} u = v; #w() {} }',
		'const o = {a, b: c, [d]: e, f() {}, [g]() {}, ...h}; ({x: y} = z); ({x: {y}} = z);',
		'import d, {e as f, g} from "m"; import * as ns from "n"; export {f as h, g}; export * as nn from "o"; export default d;',
		'export {a as b} from "m"; export const q = 1; export function r() {} export class S {}',
		'label: for (const x of y) { continue label; } for (let i in o) break; for (a.b of c);',
		'try {} catch (e) { e; } try {} catch ({message}) {}',
		'x = y; x += 1; x++; --x; delete x.y; typeof x; void x;',
		'const C = () => <A.B c={d} e="f" {...g}><h:i /></A.B>;',
		'function F() { new.target; } import.meta.url; a.b.c = d.e;',
		'enum E { A = 1, B = A } type T = {a: string}; interface I { b: number }',
		'(function g() { g; })(); (x = 1, y = x) => y;',
		'switch (a) { case b: let c = d; break; default: }',
		'{ let a = 1; function b() {} class C {} }',
	];
	const out = [];
	for (const code of programs) {
		const ast = babelParser.parse(code, {sourceType: 'module', plugins: ['jsx', 'typescript']});
		const json = JSON.parse(JSON.stringify(ast.program, (k, v) => (['leadingComments', 'trailingComments', 'innerComments'].includes(k) ? undefined : v)));
		// Walk with VISITOR_KEYS of code analyzer's copy, as @babel/traverse
		// does, and number the nodes in that order.
		const order = [];
		const walk = (node, parent, grandparent) => {
			order.push({node, parent, grandparent});
			for (const key of installed.VISITOR_KEYS[node.type] || []) {
				const v = node[key];
				if (Array.isArray(v)) {
					for (const c of v) {
						if (c) {
							walk(c, node, parent);
						}
					}
				} else if (v && typeof v === 'object' && v.type) {
					walk(v, node, parent);
				}
			}
		};
		walk(json, null, null);
		const index = new Map(order.map((e, i) => [e.node, i]));
		const ids = r => {
			const o = {};
			for (const name of Object.keys(r)) {
				o[name] = [].concat(r[name]).map(n => (index.has(n) ? index.get(n) : -1));
			}
			return o;
		};
		const nodes = order.map(({node, parent, grandparent}) => {
			const entry = {type: node.type};
			if (parent) {
				entry.referenced = installed.isReferenced(node, parent, grandparent);
				entry.binding = installed.isBinding(node, parent, grandparent);
				entry.scope = installed.isScope(node, parent);
			}
			entry.bindingIdentifiers = ids(installed.getBindingIdentifiers(node, true));
			entry.outerBindingIdentifiers = ids(installed.getBindingIdentifiers(node, false, true));
			entry.newBindingIdentifiers = ids(installed.getBindingIdentifiers(node, false, false, true));
			entry.blockScoped = installed.isBlockScoped(node);
			entry.let = installed.isLet(node);
			entry.var = installed.isVar(node);
			return entry;
		});
		out.push({code, ast: json, nodes});
	}
	return out;
}

const lines = list => '[\n' + list.map(v => JSON.stringify(v)).join(',\n') + '\n]\n';
fs.mkdirSync(outputFolder, {recursive: true});
const builders = recordBuilders();
fs.writeFileSync(path.join(outputFolder, 'builders.json'), '{"pools":' + JSON.stringify(builders.pools) + ',\n"templateElements":' + lines(builders.templateElements) + ',"cases":' + lines(builders.cases) + '}\n');
fs.writeFileSync(path.join(outputFolder, 'validate.json'), '{"pools":' + JSON.stringify({Bundled: pool(bundled).map(encode), Installed: pool(installed).map(encode)}) + ',\n"cases":' + lines(recordValidate()) + '}\n');
fs.writeFileSync(path.join(outputFolder, 'identifiers.json'), lines(recordIdentifiers()));
fs.writeFileSync(path.join(outputFolder, 'equivalent.json'), JSON.stringify(recordEquivalent()) + '\n');
fs.writeFileSync(path.join(outputFolder, 'helpers.json'), lines(recordHelpers()));
