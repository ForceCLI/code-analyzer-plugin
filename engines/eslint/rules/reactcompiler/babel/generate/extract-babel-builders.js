#!/usr/bin/env node
// Writes builders_gen.go: the lowercase builders (t.identifier(name),
// t.memberExpression(object, property, computed, optional), ...) of the two
// copies of @babel/types that the React Compiler rules use (see
// babel-types-load.js), read from the source text of each builder.
//
// Every generated builder of both copies has one of two shapes:
//
//   function memberExpression(object, property, computed = false, optional = null) {
//     const node = {type: "MemberExpression", object, property, computed, optional};
//     const defs = NODE_FIELDS.MemberExpression;
//     validate(defs.object, node, "object", object, 1);
//     ...
//     return node;
//   }
//
//   function emptyStatement() { return {type: "EmptyStatement"}; }
//
// where validate is validateInternal of validators/validate.js. The script
// fails if a builder has another shape, so that a builder with its own
// logic is not missed.
//
// Usage:
//   node extract-babel-builders.js <node_modules folder> <output .go file>

'use strict';

const fs = require('node:fs');
const {loadInstalled, loadBundled} = require('./babel-types-load.js');

const [nodeModules, output] = process.argv.slice(2);
if (!nodeModules || !output) {
	console.error('usage: node extract-babel-builders.js <node_modules folder> <output .go file>');
	process.exit(2);
}

function splitTopLevel(text) {
	const parts = [];
	let depth = 0;
	let quote = null;
	let start = 0;
	for (let i = 0; i < text.length; i++) {
		const c = text[i];
		if (quote) {
			if (c === '\\') {
				i++;
			} else if (c === quote) {
				quote = null;
			}
			continue;
		}
		if (c === '"' || c === "'") {
			quote = c;
		} else if (c === '[' || c === '(' || c === '{') {
			depth++;
		} else if (c === ']' || c === ')' || c === '}') {
			depth--;
		} else if (c === ',' && depth === 0) {
			parts.push(text.slice(start, i).trim());
			start = i + 1;
		}
	}
	if (text.slice(start).trim() !== '') {
		parts.push(text.slice(start).trim());
	}
	return parts;
}

function builders(t) {
	const out = {};
	for (const exportName of Object.keys(t)) {
		const fn = t[exportName];
		if (typeof fn !== 'function' || !/^[a-z_]/.test(exportName)) {
			continue;
		}
		const src = fn.toString().replace(/\s+/g, ' ');
		let m = /^function (\w+)\(\) \{ return \{ type: "(\w+)" \}; \}$/.exec(src);
		if (m) {
			if (t.BUILDER_KEYS[m[2]] && !out[m[2]]) {
				out[m[2]] = {exportName, params: [], keys: [], validations: []};
			}
			continue;
		}
		// bigIntLiteral of 7.29.7 first turns a bigint argument into its
		// string; Go callers pass strings, so the statement is dropped.
		const plain = src.replace(/^(function \w+\([^)]*\) \{ )if \(typeof (\w+) === "bigint"\) \{ \2 = \2\.toString\(\); \} /, '$1');
		m = /^function (\w+)\(([^)]*)\) \{ const node = \{ type: "(\w+)",? ?(.*?) \}; const defs = NODE_FIELDS\.(\w+); ((?:validate\(defs\.\w+, node, "\w+", \w+(?:, 1)?\); )*)return node; \}$/.exec(plain);
		if (!m) {
			continue;
		}
		const type = m[3];
		if (m[5] !== type) {
			throw new Error(`${exportName}: defs of ${m[5]} for a ${type}`);
		}
		const params = splitTopLevel(m[2]).map(p => {
			const eq = p.indexOf('=');
			if (eq < 0) {
				return {name: p, hasDefault: false};
			}
			// The defaults are literals.
			const value = new Function(`return (${p.slice(eq + 1).trim()});`)();
			return {name: p.slice(0, eq).trim(), hasDefault: true, value};
		});
		const paramIndex = name => {
			const i = params.findIndex(p => p.name === name);
			if (i < 0) {
				throw new Error(`${exportName}: unknown parameter ${name}`);
			}
			return i;
		};
		const keys = splitTopLevel(m[4]).map(k => {
			const colon = k.indexOf(':');
			if (colon < 0) {
				return {key: k, param: paramIndex(k)};
			}
			const value = k.slice(colon + 1).trim();
			if (/^\w+$/.test(value) && params.some(p => p.name === value)) {
				return {key: k.slice(0, colon).trim(), param: paramIndex(value)};
			}
			// A key with a constant value, such as expression: null.
			return {key: k.slice(0, colon).trim(), param: -1, value: new Function(`return (${value});`)()};
		});
		const validations = [];
		const re = /validate\(defs\.(\w+), node, "(\w+)", (\w+)(, 1)?\);/g;
		let v;
		while ((v = re.exec(m[6]))) {
			if (v[1] !== v[2]) {
				throw new Error(`${exportName}: defs.${v[1]} validates ${v[2]}`);
			}
			validations.push({key: v[2], param: paramIndex(v[3]), maybeNode: !!v[4]});
		}
		if (out[type]) {
			continue;
		}
		out[type] = {exportName, params, keys, validations};
	}
	for (const type of Object.keys(t.BUILDER_KEYS)) {
		if (!out[type]) {
			const fn = t[type[0].toLowerCase() + type.slice(1)];
			throw new Error(`no builder of the expected shape for ${type}: ${fn && fn.toString()}`);
		}
	}
	return out;
}

function goValue(v) {
	if (v === null) {
		return 'nil';
	}
	if (Array.isArray(v)) {
		if (v.length !== 0) {
			throw new Error('non-empty default array');
		}
		return 'emptyArrayDefault';
	}
	switch (typeof v) {
		case 'boolean':
			return String(v);
		case 'string':
			return JSON.stringify(v);
		case 'number':
			return `float64(${v})`;
	}
	throw new Error(`unsupported default ${JSON.stringify(v)}`);
}

function goBuilders(name, b) {
	const out = [`var ${name}Builders = map[string]*builderDef{`];
	for (const type of Object.keys(b).sort()) {
		const d = b[type];
		const params = d.params.map(p => `{name: ${JSON.stringify(p.name)}` + (p.hasDefault ? `, hasDefault: true, def: ${goValue(p.value)}` : '') + '}');
		const keys = d.keys.map(k => `{key: ${JSON.stringify(k.key)}, param: ${k.param}` + (k.param < 0 ? `, value: ${goValue(k.value)}` : '') + '}');
		const validations = d.validations.map(v => `{key: ${JSON.stringify(v.key)}, param: ${v.param}` + (v.maybeNode ? ', maybeNode: true' : '') + '}');
		out.push(`\t${JSON.stringify(type)}: {`);
		out.push(`\t\texportName: ${JSON.stringify(d.exportName)},`);
		out.push(`\t\tparams: []builderParam{${params.join(', ')}},`);
		out.push(`\t\tkeys: []builderKey{${keys.join(', ')}},`);
		out.push(`\t\tvalidations: []builderValidation{${validations.join(', ')}},`);
		out.push('\t},');
	}
	out.push('}');
	return out.join('\n');
}

const text = [
	'// Code generated by generate/extract-babel-builders.js. DO NOT EDIT.',
	'',
	'package babel',
	'',
	'// installedBuilders are the builders of Installed.',
	goBuilders('installed', builders(loadInstalled(nodeModules))),
	'',
	'// bundledBuilders are the builders of Bundled.',
	goBuilders('bundled', builders(loadBundled(nodeModules))),
	'',
].join('\n');
fs.writeFileSync(output, text);
