#!/usr/bin/env node
// Records what the installed jsx-ast-utils 3.3.5 returns for the JSX
// elements of its tests (the extractProp('<div ... />') snippets of
// __tests__/src at tag v3.3.5) and of the snippets in this file, parsed
// with code analyzer's parsers for .jsx files (@babel/eslint-parser) and
// .tsx files (@typescript-eslint/parser): for each opening element its
// elementType, and for each attribute its propName, getPropValue and
// getLiteralPropValue, and getProp and hasProp of each attribute name.
//
// Usage:
//   node extract-jsx-ast-utils-cases.js <node_modules folder> <jsx-ast-utils checkout> <output file>

'use strict';

const fs = require('node:fs');
const path = require('node:path');

const [nodeModules, checkout, outputFile] = process.argv.slice(2);
if (!nodeModules || !checkout || !outputFile) {
	console.error('usage: node extract-jsx-ast-utils-cases.js <node_modules folder> <jsx-ast-utils checkout> <output file>');
	process.exit(2);
}

const resolveInstalled = (request) => require.resolve(request, {paths: [nodeModules]});
const eslintDir = path.dirname(resolveInstalled('eslint/package.json'));
const {Linter} = require(path.join(eslintDir, 'lib/api.js'));
const babelParser = require(resolveInstalled('@babel/eslint-parser'));
const tsParser = require(resolveInstalled('@typescript-eslint/parser'));
const utils = require(resolveInstalled('jsx-ast-utils'));

const languageOptions = JSON.parse(fs.readFileSync(path.join(__dirname, '../../language_options.json'), 'utf8'));
const engineDir = path.dirname(resolveInstalled('@salesforce/code-analyzer-eslint-engine/package.json'));
const babelParserOptions = {
	...languageOptions['.jsx'].parserOptions,
	babelOptions: {
		...languageOptions['.jsx'].parserOptions.babelOptions,
		configFile: false,
		presets: [require.resolve('@babel/preset-react', {paths: [engineDir]})],
	},
};
const tsParserOptions = {...languageOptions['.tsx'].parserOptions, projectService: undefined};

const extra = [
	'<div foo={1 + "a"} bar={[1, 2] + 1} baz={({}) + "x"} />',
	'<div foo={Math} bar={Array} baz={String + ""} qux={Math + ""} />',
	'<div foo={"toString" in {}} bar={1 in [1, 2]} baz={"a" in "abc"} />',
	'<div foo={[] instanceof Array} bar={({}) instanceof Object} baz={1 instanceof Number} />',
	'<div foo={1 == "1"} bar={null == undefined} baz={true == 1} qux={[1] == 1} />',
	'<div foo={"b" < "a"} bar={"10" < 9} baz={NaN < 1} qux={null >= 0} />',
	'<div foo={5 % 3} bar={-5 % 3} baz={1 / 0} qux={~5} quux={1 << 33} />',
	'<div foo={-1 >>> 0} bar={"a" - 1} baz={+"12"} qux={-"x"} />',
	'<div foo={x++} bar={++x} baz={x--} qux={--x} />',
	'<div foo={() => 1} bar={function () {}} baz={(() => 1) + ""} />',
	'<div foo={{a: 1, ...{b: 2}, ...c, [d]: 3, 2: 4, 1: 5}} />',
	'<div foo={{Array: 1, true: 2, "false": 3}} />',
	'<div foo={a ?? "b"} bar={null ?? "b"} baz={0 || "x"} qux={1 && 0} />',
	'<div foo={a?.b} bar={a?.b.c} baz={a?.()} qux={a?.b?.(c)} />',
	'<div foo={`a${b}c${d.e}f${1}`} bar={tag`x${y}`} />',
	'<div foo={a = b} bar={a += 1} />',
	'<div foo={(a, b, 1)} bar={[, 1, , 2]} baz={[...a]} />',
	'<div foo={new Foo()} bar={this} baz={this.props.x} qux={typeof a} quux={void 0} />',
	'<div foo={/re/g} bar={10n} baz={0x10} qux={1e21} quux={0.1 + 0.2} />',
	'<div foo={await x} bar={class {}} baz={a ? b : c} qux={true ? "y" : "n"} />',
	'<div foo={<span>a{b}c</span>} bar={<></>} baz={<><b /></>} qux={<a.b />} />',
	'<div foo=<span /> bar=<>x</> />',
	'<div foo="TRUE" bar="False" baz="x" qux={"true"} />',
	'<div foo={null} bar={undefined} baz={Infinity} qux={-Infinity} />',
	'<div {...{a: 1, b: "x", c: d}} e="f" />',
	'<div {...{key: 1}} {...props} />',
	'<div foo={} bar={/* c */} />',
	'<div foo={delete a.b} bar={!0} baz={!!"x"} />',
	'<div foo={a!} bar={a!.b} baz={a.b!} qux={a!.b!.c} />',
	'<div foo={a as any} bar={(a as any) as B} baz={(() => 1) as any} />',
	'<div foo={a satisfies B} bar={<T,>(x: T) => x} />',
	'<div foo={this!.a} bar={f()!.a} baz={a![0]} qux={a!?.b} />',
	'<a.b.c foo="1" />',
	'<a:b c:d="e" />',
];

function extractSnippets() {
	const dir = path.join(checkout, '__tests__', 'src');
	const snippets = [];
	for (const file of fs.readdirSync(dir).sort()) {
		const text = fs.readFileSync(path.join(dir, file), 'utf8');
		const re = /extractProp\('((?:[^'\\]|\\.)*)'/g;
		let m;
		while ((m = re.exec(text))) {
			// eslint-disable-next-line no-new-func
			snippets.push(Function(`return '${m[1]}';`)());
		}
	}
	return [...new Set(snippets)];
}

function serialize(v) {
	if (v === undefined) {
		return {undefined: true};
	}
	if (v === null || typeof v === 'boolean' || typeof v === 'string') {
		return v;
	}
	if (typeof v === 'number') {
		return Number.isFinite(v) && !Object.is(v, -0) ? v : {number: String(Object.is(v, -0) ? '-0' : v)};
	}
	if (typeof v === 'bigint') {
		return {bigint: String(v)};
	}
	if (v === Math) {
		return {builtin: 'Math'};
	}
	if (typeof v === 'function') {
		for (const name of ['Array', 'Date', 'Number', 'Object', 'String']) {
			if (v === globalThis[name]) {
				return {builtin: name};
			}
		}
		return {function: true};
	}
	if (v instanceof RegExp) {
		return {regexp: String(v)};
	}
	if (Array.isArray(v)) {
		return {array: Array.from(v, serialize)};
	}
	return {object: Object.keys(v).map((k) => [k, serialize(v[k])])};
}

function record(code, kind) {
	const elements = [];
	const linter = new Linter();
	const rule = {
		create() {
			return {
				'JSXOpeningElement, JSXOpeningFragment'(node) {
					if (node.type === 'JSXOpeningFragment') {
						elements.push({elementType: utils.elementType(node)});
						return;
					}
					const attributes = node.attributes.map((a) => {
						if (a.type !== 'JSXAttribute') {
							return {spread: true};
						}
						const name = utils.propName(a);
						let str;
						try {
							str = String(utils.getPropValue(a));
						} catch {
							str = null;
						}
						return {
							name,
							value: serialize(utils.getPropValue(a)),
							literal: serialize(utils.getLiteralPropValue(a)),
							string: str,
							typeOf: typeof utils.getPropValue(a),
						};
					});
					const lookups = {};
					for (const name of ['foo', 'FOO', 'bar', 'a', 'b', 'c', 'key', 'e', 'c:d']) {
						const prop = utils.getProp(node.attributes, name);
						const caseSensitive = utils.getProp(node.attributes, name, {ignoreCase: false});
						lookups[name] = {
							found: prop !== undefined,
							value: prop === undefined ? null : serialize(utils.getPropValue(prop)),
							caseSensitive: caseSensitive !== undefined,
							has: utils.hasProp(node.attributes, name),
							hasLoose: utils.hasProp(node.attributes, name, {spreadStrict: false, ignoreCase: true}),
						};
					}
					elements.push({elementType: utils.elementType(node), attributes, lookups});
				},
			};
		},
	};
	const config = {
		files: ['**/*', '**/*.*'],
		plugins: {t: {rules: {r: rule}}},
		rules: {'t/r': 'error'},
		languageOptions: kind === 'typescript'
			? {parser: tsParser, parserOptions: tsParserOptions}
			: {parser: babelParser, parserOptions: babelParserOptions},
	};
	const messages = linter.verify(code, config, kind === 'typescript' ? 'test.tsx' : 'test.jsx');
	const fatal = messages.find((m) => m.fatal);
	return {code, parser: kind, fatal: Boolean(fatal), elements};
}

const cases = [];
for (const code of [...extractSnippets(), ...extra]) {
	for (const kind of ['babel', 'typescript']) {
		cases.push(record(code, kind));
	}
}
fs.writeFileSync(outputFile, JSON.stringify(cases, null, 1) + '\n');
console.log(`${cases.length} cases`);
