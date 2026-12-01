#!/usr/bin/env node
// Writes types_tables_gen.go: the tables of the two copies of @babel/types
// that the React Compiler rules use (see babel-types-load.js), as Go values:
// the node types in definition order, VISITOR_KEYS, ALIAS_KEYS,
// FLIPPED_ALIAS_KEYS, BUILDER_KEYS, DEPRECATED_KEYS, the keys of
// getBindingIdentifiers and NODE_FIELDS with their validators.
//
// A validator is a JavaScript function. The functions that the factories of
// definitions/utils.js return (assertValueType, assertOneOf, assertNodeType,
// assertNodeOrValueType, assertEach, chain, assertShape) are recognised by
// their source text and written as data. A function with an empty body is
// written as a validator that accepts every value (its properties only
// describe the field). Any other function is written as a "custom"
// validator named after the field that uses it; types_validate.go
// implements each one by hand and fails a test if a name is missing.
//
// Usage:
//   node extract-babel-types-tables.js <node_modules folder> <output .go file>

'use strict';

const fs = require('node:fs');
const {loadInstalled, loadBundled} = require('./babel-types-load.js');

const [nodeModules, output] = process.argv.slice(2);
if (!nodeModules || !output) {
	console.error('usage: node extract-babel-types-tables.js <node_modules folder> <output .go file>');
	process.exit(2);
}

function normalized(fn) {
	return fn.toString().replace(/\s+/g, ' ');
}

function classify(fn) {
	const src = normalized(fn);
	if (/^(function\s*\w*\s*\([^)]*\)\s*\{\s*\}|\(\s*\)\s*=>\s*\{\s*\})$/.test(src)) {
		return 'noop';
	}
	if (src.includes('getType(val) === type') && 'type' in fn && !src.includes('_is.default')) {
		return 'valueType';
	}
	if (src.includes('values.includes(val)') && fn.oneOf) {
		return 'oneOf';
	}
	if (fn.oneOfNodeTypes && (src.includes('expandedTypes.has(valType)') || /for \(const type of types\) \{ if \(\(0, _is\.default\)\(type, val\)\)/.test(src))) {
		return 'nodeType';
	}
	if (fn.oneOfNodeOrValueTypes && (src.includes('primitiveType === type') || src.includes('getType(val) === type || (0, _is.default)(type, val)'))) {
		return 'nodeOrValueType';
	}
	if (fn.each && src.includes('if (!Array.isArray(val)) return;')) {
		return 'each';
	}
	if (fn.chainOf && src.includes('for (const fn of fns)')) {
		return 'chain';
	}
	if (fn.shapeOf && src.includes('validateField)(node, property, val[property]')) {
		return 'shape';
	}
	return 'custom';
}

function tables(t) {
	const customs = new Map();
	function validator(fn, where) {
		if (!fn) {
			return null;
		}
		const kind = classify(fn);
		switch (kind) {
			case 'noop':
				return {kind};
			case 'valueType':
				return {kind, types: [fn.type]};
			case 'oneOf':
				return {kind, values: fn.oneOf};
			case 'nodeType':
				return {kind, types: fn.oneOfNodeTypes};
			case 'nodeOrValueType':
				return {kind, types: fn.oneOfNodeOrValueTypes};
			case 'each':
				return {kind, each: validator(fn.each, where + '[]')};
			case 'chain':
				return {kind, chain: fn.chainOf.map((f, i) => validator(f, `${where}#${i}`))};
			case 'shape':
				return {kind, shape: Object.keys(fn.shapeOf).map(k => field(k, fn.shapeOf[k], `${where}.${k}`))};
		}
		// Functions with the same source text can close over different
		// values, so each use is its own custom validator.
		customs.set(where, normalized(fn));
		return {kind: 'custom', custom: where};
	}
	function field(name, def, where) {
		return {
			name,
			optional: !!def.optional,
			deprecated: !!def.deprecated,
			default: def.default,
			validate: validator(def.validate, where),
		};
	}
	const types = Object.keys(t.VISITOR_KEYS);
	const fields = {};
	for (const type of types) {
		fields[type] = Object.keys(t.NODE_FIELDS[type]).map(name => field(name, t.NODE_FIELDS[type][name], `${type}.${name}`));
	}
	return {
		types,
		visitorKeys: t.VISITOR_KEYS,
		aliasKeys: t.ALIAS_KEYS,
		flippedAliasKeys: t.FLIPPED_ALIAS_KEYS,
		builderKeys: t.BUILDER_KEYS,
		deprecatedKeys: t.DEPRECATED_KEYS,
		bindingIdentifierKeys: t.getBindingIdentifiers.keys,
		fields,
		customs: [...customs.keys()],
	};
}

function goString(s) {
	return JSON.stringify(s);
}

function goStrings(list) {
	return '[]string{' + list.map(goString).join(', ') + '}';
}

function goValue(v) {
	if (v === null || v === undefined) {
		return 'nil';
	}
	if (Array.isArray(v)) {
		if (v.length !== 0) {
			throw new Error('non-empty default array');
		}
		return '[]*Node{}';
	}
	switch (typeof v) {
		case 'boolean':
			return String(v);
		case 'string':
			return goString(v);
		case 'number':
			return `float64(${v})`;
	}
	throw new Error(`unsupported value ${JSON.stringify(v)}`);
}

function goValidator(v, indent) {
	if (!v) {
		return 'nil';
	}
	const parts = [`kind: v${v.kind[0].toUpperCase()}${v.kind.slice(1)}`];
	if (v.types) {
		parts.push('types: ' + goStrings(v.types));
	}
	if (v.values) {
		parts.push('values: []any{' + v.values.map(goValue).join(', ') + '}');
	}
	if (v.each) {
		parts.push('each: ' + goValidator(v.each, indent));
	}
	if (v.chain) {
		parts.push('chain: []*validator{' + v.chain.map(c => goValidator(c, indent)).join(', ') + '}');
	}
	if (v.shape) {
		parts.push('shape: []fieldDef{' + v.shape.map(f => goField(f, indent)).join(', ') + '}');
	}
	if (v.custom) {
		parts.push('custom: ' + goString(v.custom));
	}
	return '&validator{' + parts.join(', ') + '}';
}

function goField(f, indent) {
	const parts = [`name: ${goString(f.name)}`];
	if (f.optional) {
		parts.push('optional: true');
	}
	if (f.deprecated) {
		parts.push('deprecated: true');
	}
	if (f.default !== null && f.default !== undefined) {
		parts.push('def: ' + goValue(f.default));
	}
	if (f.validate) {
		parts.push('validate: ' + goValidator(f.validate, indent));
	}
	return '{' + parts.join(', ') + '}';
}

function goStringMap(m, keys) {
	const lines = [];
	for (const k of keys || Object.keys(m)) {
		if (m[k] === undefined) {
			continue;
		}
		lines.push(`\t\t${goString(k)}: ${goStrings(m[k])},`);
	}
	return 'map[string][]string{\n' + lines.join('\n') + '\n\t}';
}

function goTables(name, version, tb) {
	const out = [];
	out.push(`// ${name} holds the tables of ${version}.`);
	out.push(`var ${name} = &Types{`);
	out.push(`\tname: ${goString(name)},`);
	out.push('\ttypes: ' + goStrings(tb.types) + ',');
	out.push('\tvisitorKeys: ' + goStringMap(tb.visitorKeys, tb.types) + ',');
	out.push('\taliasKeys: ' + goStringMap(tb.aliasKeys, tb.types) + ',');
	out.push('\tflippedAliasKeys: ' + goStringMap(tb.flippedAliasKeys) + ',');
	out.push('\tbuilderKeys: ' + goStringMap(tb.builderKeys, tb.types) + ',');
	out.push('\tdeprecatedKeys: map[string]string{' + Object.entries(tb.deprecatedKeys).map(([k, v]) => `${goString(k)}: ${goString(v)}`).join(', ') + '},');
	out.push('\tbindingIdentifierKeys: ' + goStringMap(tb.bindingIdentifierKeys) + ',');
	out.push('\tfields: map[string][]fieldDef{');
	for (const type of tb.types) {
		out.push(`\t\t${goString(type)}: {`);
		for (const f of tb.fields[type]) {
			out.push('\t\t\t' + goField(f, '') + ',');
		}
		out.push('\t\t},');
	}
	out.push('\t},');
	out.push('\tcustoms: ' + goStrings(tb.customs) + ',');
	out.push('}');
	return out.join('\n');
}

const installed = loadInstalled(nodeModules);
const installedVersion = require(require.resolve('@babel/types/package.json', {paths: [nodeModules]})).version;
const bundled = loadBundled(nodeModules);

const text = [
	'// Code generated by generate/extract-babel-types-tables.js. DO NOT EDIT.',
	'',
	'package babel',
	'',
	goTables("Installed", `code analyzer's @babel/types ${installedVersion}, which @babel/traverse uses`, tables(installed)),
	'',
	goTables("Bundled", 'the copy of @babel/types in the bundle of eslint-plugin-react-hooks 7.1.1, which the compiler calls', tables(bundled)),
	'',
].join('\n');
fs.writeFileSync(output, text);
