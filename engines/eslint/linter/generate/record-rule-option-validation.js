#!/usr/bin/env node
// Records how ESLint 9.39.5 validates rule options, for the tests of the
// Go port of ajv (linter/ajv) and of the validation of /* eslint */
// comments.
//
// For each rule of engines/eslint/catalog.json, option lists are generated
// from the rule's schema (values that the schema accepts and values that
// it rejects, with types, enums, properties, items and limits of the
// schema), and
//
//   - validated with ESLint's ajv instance (lib/shared/ajv.js) and the
//     schema that ESLint builds from meta.schema (getRuleOptionsSchema of
//     lib/config/config.js). The errors (keyword, message, params, data)
//     and the options after the validation, with the defaults ajv
//     assigns, are written to ../ajv/testdata/rule_option_cases.json.
//   - for a sample of the lists, linted with the installed ESLint's Linter
//     as the comment /* eslint <rule>: [2, ...options] */, with the rule
//     replaced by one with the catalog's meta.schema and
//     meta.defaultOptions that records the options it receives
//     (context.options, without the defaultOptions of rules made with
//     typescript-eslint's RuleCreator, which their create functions
//     merge). The messages and the received options are written to
//     ../../testdata/inline_rule_option_cases.json.
//
// The cases of CONSTRUCT_CASES, one or more for each schema construct,
// are validated with the same ajv instance and written to
// ../ajv/testdata/construct_cases.json. The script gives the same output
// on every run.
//
// Usage:
//   node record-rule-option-validation.js <node_modules folder>

'use strict';

const fs = require('node:fs');
const path = require('node:path');

const [nodeModules] = process.argv.slice(2);
if (!nodeModules) {
	console.error('usage: node record-rule-option-validation.js <node_modules folder>');
	process.exit(2);
}
const eslintDir = path.dirname(require.resolve('eslint/package.json', {paths: [nodeModules]}));
const ajv = require(path.join(eslintDir, 'lib/shared/ajv.js'))();
const {Linter} = require(path.join(eslintDir, 'lib/api.js'));
const builtinRules = require(path.join(eslintDir, 'lib/rules'));
const catalog = JSON.parse(fs.readFileSync(path.join(__dirname, '..', '..', 'catalog.json'), 'utf8'));

const MAX_LISTS_PER_RULE = 14;
const MAX_LISTS_PER_LARGE_RULE = 40;
const LARGE_SCHEMA_LENGTH = 1500;
const MAX_INLINE_PER_RULE = 4;

// getRuleOptionsSchema of lib/config/config.js, with the catalog's null for
// an undefined meta.schema.
function optionsSchema(schema) {
	if (schema === null || schema === undefined) {
		return {type: 'array', minItems: 0, maxItems: 0};
	}
	if (schema === false) {
		return null;
	}
	if (Array.isArray(schema)) {
		if (schema.length) {
			return {type: 'array', items: schema, minItems: 0, maxItems: schema.length};
		}
		return {type: 'array', minItems: 0, maxItems: 0};
	}
	return schema;
}

function resolvePointer(root, ref) {
	if (!ref.startsWith('#')) {
		return undefined;
	}
	let s = root;
	for (const part of ref.slice(1).split('/').filter(Boolean)) {
		if (s === undefined || s === null) {
			return undefined;
		}
		s = s[part.replace(/~1/g, '/').replace(/~0/g, '~')];
	}
	return s;
}

function uniqueByJSON(values, limit) {
	const seen = new Set();
	const result = [];
	for (const v of values) {
		const key = JSON.stringify(v);
		if (key === undefined || seen.has(key)) {
			continue;
		}
		seen.add(key);
		result.push(v);
		if (result.length >= limit) {
			break;
		}
	}
	return result;
}

// candidates returns values to try for a schema: some that the schema is
// meant to accept and some that it is meant to reject. ajv decides which
// they are.
function candidates(schema, root, depth) {
	if (depth > 6) {
		return ['x', 1, {}];
	}
	if (schema === true || schema === undefined) {
		return ['any', 2];
	}
	if (schema === false) {
		return ['rejected'];
	}
	if (typeof schema !== 'object' || schema === null) {
		return [];
	}
	if (schema.$ref) {
		const target = resolvePointer(root, schema.$ref);
		return target === undefined ? ['x'] : candidates(target, root, depth + 1);
	}
	const out = [];
	const add = (...values) => out.push(...values);
	for (const key of ['anyOf', 'oneOf', 'allOf']) {
		if (Array.isArray(schema[key])) {
			for (const sub of schema[key]) {
				add(...candidates(sub, root, depth + 1).slice(0, 6));
			}
		}
	}
	if (schema.not) {
		add(...candidates(schema.not, root, depth + 1).slice(0, 3));
	}
	if (schema.if) {
		add(...candidates(schema.if, root, depth + 1).slice(0, 3));
		if (schema.then) {
			add(...candidates(schema.then, root, depth + 1).slice(0, 3));
		}
	}
	if (Array.isArray(schema.enum)) {
		add(...schema.enum.slice(0, 4), 'not-in-enum', 12345);
	}
	if ('const' in schema) {
		add(schema.const, 'other-than-const');
	}
	const types = schema.type === undefined ? [] : [].concat(schema.type);
	const inferred = types.length ? types : [
		schema.properties || schema.additionalProperties !== undefined || schema.required || schema.patternProperties ? 'object' : null,
		schema.items !== undefined ? 'array' : null,
		schema.minLength !== undefined || schema.pattern ? 'string' : null,
		schema.minimum !== undefined ? 'number' : null,
	].filter(Boolean);
	for (const type of inferred) {
		switch (type) {
			case 'string':
				add('abc', '', 'with space');
				if (schema.pattern) {
					add('123', 'ABC', 'a-b');
				}
				add(7);
				break;
			case 'number':
			case 'integer':
				add(0, 1, 5);
				if (schema.minimum !== undefined) {
					add(schema.minimum, schema.minimum - 1, schema.minimum + 0.5);
				}
				add(1.5, -1, 'nine');
				break;
			case 'boolean':
				add(true, false, 'yes');
				break;
			case 'null':
				add(null);
				break;
			case 'array': {
				const items = schema.items;
				let itemValues;
				if (Array.isArray(items)) {
					const tuples = [[]];
					let prefix = [];
					for (const item of items) {
						const values = candidates(item, root, depth + 1);
						if (!values.length) {
							break;
						}
						prefix = [...prefix, values[0]];
						tuples.push(prefix, [...prefix.slice(0, -1), values[values.length - 1]]);
					}
					tuples.push([...prefix, 'extra']);
					add(...tuples);
				} else {
					itemValues = candidates(items, root, depth + 1);
					add([], itemValues.slice(0, 2), [itemValues[0], itemValues[0]].filter(v => v !== undefined));
					add(...itemValues.slice(0, 8).map(v => [v]));
					if (itemValues.length > 2) {
						add([itemValues[itemValues.length - 1]]);
					}
				}
				add('not-an-array');
				break;
			}
			case 'object': {
				add({});
				const props = schema.properties || {};
				const full = {};
				for (const [name, sub] of Object.entries(props).slice(0, 12)) {
					const values = candidates(sub, root, depth + 1);
					if (values.length) {
						full[name] = values[0];
						add({[name]: values[0]});
						if (values.length > 1) {
							add({[name]: values[values.length - 1]});
						}
					}
				}
				add(full, {...full, unknownProperty: 1});
				// Objects with the k-th candidate of every property, and with
				// the required properties only.
				for (let k = 1; k < 3; k++) {
					const variant = {};
					for (const [name, sub] of Object.entries(props).slice(0, 12)) {
						const values = candidates(sub, root, depth + 1);
						if (values.length) {
							variant[name] = values[Math.min(k, values.length - 1)];
						}
					}
					add(variant);
				}
				if (Array.isArray(schema.required)) {
					add(Object.fromEntries(Object.entries(full).filter(([name]) => schema.required.includes(name))));
				}
				if (schema.patternProperties) {
					for (const [pattern, sub] of Object.entries(schema.patternProperties)) {
						const values = candidates(sub, root, depth + 1);
						add({[pattern.replace(/[^a-zA-Z0-9]/g, '') || 'k']: values[0]});
					}
				}
				if (schema.additionalProperties && typeof schema.additionalProperties === 'object') {
					const values = candidates(schema.additionalProperties, root, depth + 1);
					add({someKey: values[0]}, {someKey: values[values.length - 1]});
				}
				add('not-an-object', ['in', 'array']);
				break;
			}
		}
	}
	if (!out.length) {
		add('x', 3, {}, []);
	}
	return uniqueByJSON(out.filter(v => v !== undefined), 24);
}

// Option lists written by hand for rules whose schemas the generator
// covers poorly: configurations from the rules' documentation and some
// that their schemas reject.
const EXTRA_LISTS = {
	'@typescript-eslint/naming-convention': [
		[{selector: 'default', format: ['camelCase']}],
		[{selector: 'variable', format: ['camelCase', 'UPPER_CASE'], leadingUnderscore: 'allow'}, {selector: 'typeLike', format: ['PascalCase']}],
		[{selector: 'variable', modifiers: ['const'], format: null}],
		[{selector: ['variable', 'function'], format: ['camelCase'], custom: {regex: '^I[A-Z]', match: false}}],
		[{selector: 'variable', types: ['boolean'], format: ['PascalCase'], prefix: ['is', 'should']}],
		[{selector: 'variable'}],
		[{selector: 'bogus', format: []}],
		[{selector: 'variable', format: ['camelCase'], types: ['boolean'], extra: 1}],
		[{selector: 'variable', format: ['notAFormat']}],
		[{selector: 'memberLike', modifiers: ['private'], format: ['camelCase'], leadingUnderscore: 'require'}],
	],
	'@typescript-eslint/member-ordering': [
		[{default: ['signature', 'field', 'constructor', 'method']}],
		[{default: {memberTypes: ['field', 'method'], order: 'alphabetically'}}],
		[{default: ['nope']}],
		[{classes: {memberTypes: 'never', optionalityOrder: 'required-first'}}],
	],
	'no-restricted-imports': [
		['lodash'],
		[{paths: [{name: 'lodash', message: 'no'}], patterns: ['foo/*']}],
		[{patterns: [{group: ['a/*'], message: 'm'}]}],
		[{paths: [{message: 'x'}]}],
		[{paths: [{name: 'a', importNames: ['b'], allowImportNames: ['c']}]}],
	],
	'no-restricted-syntax': [['WithStatement', {selector: 'ForInStatement', message: 'no'}], [{message: 'no selector'}]],
	'eqeqeq': [['always', {null: 'ignore'}], ['smart'], ['smart', {null: 'ignore'}]],
	'func-names': [['as-needed', {generators: 'never'}], ['always', {generators: 'sometimes'}]],
	'logical-assignment-operators': [['always', {enforceForIfStatements: true}], ['never'], ['never', {enforceForIfStatements: true}]],
	'react/jsx-newline': [[{prevent: false, allowMultilines: true}], [{prevent: true, allowMultilines: false}]],
	'jest/valid-title': [[{mustMatch: {it: '^should'}}], [{mustNotMatch: ['^x', 'msg']}], [{disallowedWords: ['correct']}], [{mustMatch: {notAKey: 'x'}}]],
	'@lwc/lwc-platform/no-inline-disable': [[{whitelist: ['a/**']}], [{someKey: 1}]],
	'react/jsx-curly-spacing': [[{when: 'always', children: true}], ['always', {allowMultiline: false}], [{when: 'sometimes'}]],
	'react/sort-comp': [[{order: ['static-methods', 'lifecycle', 'render'], groups: {lifecycle: ['displayName']}}], [{order: 'render'}]],
	'react/jsx-no-script-url': [[[{name: 'Link', props: ['to']}]], [[{name: 'Link'}]], [{includeFromSettings: true}]],
	'react/jsx-props-no-spreading': [[{html: 'ignore', exceptions: ['Image']}], [{explicitSpread: 'sometimes'}], [{html: 'ignore', custom: 'ignore', exceptions: []}]],
	'no-restricted-properties': [[{object: 'Math', property: 'pow'}], [{allowObjects: ['a']}], [{}], [{property: 'x', allowProperties: ['y']}]],
	'@typescript-eslint/ban-ts-comment': [[{'ts-ignore': 'allow-with-description', minimumDescriptionLength: 3}], [{'ts-expect-error': {descriptionFormat: '^: TS\\d+'}}], [{'ts-nocheck': 'sometimes'}]],
	'@typescript-eslint/array-type': [[{default: 'generic', readonly: 'array-simple'}], [{default: 'tuple'}]],
	'@typescript-eslint/explicit-member-accessibility': [[{accessibility: 'explicit', overrides: {constructors: 'no-public'}}], [{overrides: {unknown: 'off'}}]],
	'no-magic-numbers': [[{ignore: [0, 1, '1n'], ignoreArrayIndexes: true}], [{ignore: ['x']}], [{ignore: [1, 1]}]],
	'react/boolean-prop-naming': [[{rule: '^is[A-Z]', validateNested: true}], [{propTypeNames: ['bool', 'bool']}]],
	'react/jsx-tag-spacing': [[{closingSlash: 'always', beforeSelfClosing: 'proportional-always'}], [{afterOpening: 'sometimes'}]],
	'@typescript-eslint/init-declarations': [['never', {ignoreForLoopInit: true}], ['always', {ignoreForLoopInit: true}]],
	'react/jsx-boolean-value': [['never', {always: ['personal']}], ['always', {never: ['a', 'a']}]],
};

// optionLists returns option lists (the options after the severity) for
// a rule's schema.
function optionLists(rawSchema) {
	const lists = [[]];
	const schema = optionsSchema(rawSchema);
	if (schema === null) {
		lists.push(['anything'], [{}, 1]);
	} else if (Array.isArray(rawSchema) && rawSchema.length) {
		const firsts = candidates(rawSchema[0], schema, 0);
		for (const v of firsts) {
			lists.push([v]);
		}
		if (rawSchema.length > 1) {
			const seconds = candidates(rawSchema[1], schema, 0);
			for (const v of seconds.slice(0, 6)) {
				lists.push([firsts[0], v]);
			}
		}
		lists.push([...rawSchema.map(s => candidates(s, schema, 0)[0]), 'one too many']);
	} else if (Array.isArray(rawSchema) || rawSchema === null) {
		lists.push([1], [{}]);
	} else {
		for (const v of candidates(schema, schema, 0)) {
			if (Array.isArray(v)) {
				lists.push(v);
			}
		}
		lists.push(['unexpected'], [{}, {}, {}]);
	}
	return uniqueByJSON(lists, 1000);
}

// mutations returns copies of an option list with one change each: an
// extra property in an object, a number for a string, a string for a
// boolean or a number, an object for an array, or a repeated array
// element.
function mutations(options) {
	const result = [];
	const visit = (value, replace) => {
		if (Array.isArray(value)) {
			replace({});
			if (value.length) {
				replace([...value, value[0]]);
			}
			value.forEach((item, i) => visit(item, v => replace(value.map((x, j) => (j === i ? v : x)))));
		} else if (value && typeof value === 'object') {
			replace({...value, mutatedProperty: true});
			for (const key of Object.keys(value)) {
				visit(value[key], v => replace({...value, [key]: v}));
			}
		} else if (typeof value === 'string') {
			replace(1);
		} else if (typeof value === 'boolean' || typeof value === 'number') {
			replace('mutated');
		}
	};
	options.forEach((item, i) => visit(item, v => result.push(options.map((x, j) => (j === i ? v : x)))));
	return result.slice(0, 30);
}

// Picks up to n lists spread over the whole list, so that the sample has
// both accepted and rejected lists.
function spread(list, n) {
	if (list.length <= n) {
		return list;
	}
	const result = [];
	for (let i = 0; i < n; i++) {
		result.push(list[Math.floor(i * (list.length - 1) / (n - 1))]);
	}
	return result;
}

function pluginOf(ruleId) {
	if (!ruleId.includes('/')) {
		return null;
	}
	const pluginName = ruleId.startsWith('@') ? ruleId.slice(0, ruleId.lastIndexOf('/')) : ruleId.slice(0, ruleId.indexOf('/'));
	return {pluginName, ruleName: ruleId.slice(pluginName.length + 1)};
}

let received = null;
const plugins = {};
for (const info of catalog.rules) {
	const meta = {};
	if (info.schema !== null) {
		meta.schema = info.schema;
	}
	if (info.defaultOptions !== null && info.defaultOptionsInMeta) {
		meta.defaultOptions = info.defaultOptions;
	}
	const create = context => {
		received = JSON.stringify(context.options);
		return {};
	};
	const id = pluginOf(info.name);
	if (id) {
		plugins[id.pluginName] ??= {rules: {}};
		plugins[id.pluginName].rules[id.ruleName] = {meta, create};
	} else {
		// A core rule: its real meta, with a create function that records
		// the options.
		const rule = builtinRules.get(info.name);
		rule.create = create;
	}
}
const linter = new Linter({configType: 'flat'});

const ajvCases = [];
const inlineCases = [];
for (const info of catalog.rules) {
	const schema = optionsSchema(info.schema);
	const validate = schema === null ? null : ajv.compile(schema);
	const large = JSON.stringify(info.schema).length > LARGE_SCHEMA_LENGTH;
	let generated = optionLists(info.schema);
	if (validate) {
		// Variants of the accepted lists with one change each.
		const accepted = generated.filter(options => validate(JSON.parse(JSON.stringify(options))));
		generated = uniqueByJSON([...generated, ...accepted.flatMap(mutations)], 2000);
	}
	const extra = EXTRA_LISTS[info.name] || [];
	const lists = uniqueByJSON([...extra, ...spread(generated, large ? MAX_LISTS_PER_LARGE_RULE : MAX_LISTS_PER_RULE)], 1000);
	const rule = {rule: info.name, schema, cases: []};
	for (const options of lists) {
		const data = JSON.parse(JSON.stringify(options));
		let valid = true, errors = [];
		if (validate) {
			valid = validate(data);
			errors = (validate.errors || []).map(e => ({
				keyword: e.keyword,
				message: e.message,
				params: e.params,
				data: e.data === undefined ? '<undefined>' : JSON.stringify(e.data),
			}));
		}
		rule.cases.push({options, valid, errors, result: JSON.stringify(data)});
	}
	ajvCases.push(rule);

	for (const options of uniqueByJSON([...extra, ...spread(lists, MAX_INLINE_PER_RULE)], 1000)) {
		const code = `/* eslint ${info.name}: ${JSON.stringify([2, ...options])} */\nfoo;\n`;
		received = null;
		let messages, error;
		try {
			messages = linter.verify(code, [{plugins}]).map(m => ({
				ruleId: m.ruleId, severity: m.severity, message: m.message, fatal: Boolean(m.fatal),
				line: m.line, column: m.column, endLine: m.endLine, endColumn: m.endColumn,
			}));
		} catch (e) {
			error = e.message.split('\n')[0];
		}
		inlineCases.push({rule: info.name, code, messages, error, received});
	}
}

// One or more cases for each schema construct the port implements, with
// the behaviors of ajv's generated code that the cases of the rules may
// not reach. They are written to ../ajv/testdata/construct_cases.json.
const CONSTRUCT_CASES = [
	['type string', {type: 'string'}, ['a', 1]],
	['type integer', {type: 'integer'}, [1, 1.5, '1']],
	['type number', {type: 'number'}, [1.5, 'x', null]],
	['type boolean', {type: 'boolean'}, [true, 0]],
	['type null', {type: 'null'}, [null, 0]],
	['type array of types', {type: ['array', 'boolean']}, [[], true, 'x']],
	['type with a keyword of another type', {type: 'string', minItems: 1}, ['a', []]],
	['type object without object keywords', {type: 'object', minLength: 1}, [{}, 'abc', []]],
	['enum', {enum: ['a', 1, null, {b: [1]}]}, ['a', {b: [1]}, {b: [2]}, 'c']],
	['const', {const: {a: 1}}, [{a: 1}, {a: 2}]],
	['properties', {type: 'object', properties: {a: {type: 'string'}, b: {type: 'number'}}}, [{a: 'x'}, {a: 1}, {a: 'x', b: 'y'}, {c: 1}]],
	['additionalProperties false with properties', {type: 'object', properties: {a: {}, b: {}}, additionalProperties: false}, [{a: 1}, {a: 1, c: 2, d: 3}]],
	['additionalProperties false without properties', {type: 'object', additionalProperties: false}, [{}, {x: 1}]],
	['additionalProperties schema', {type: 'object', properties: {a: {}}, additionalProperties: {type: 'string'}}, [{a: 1, b: 'x'}, {a: 1, b: 2}]],
	['additionalProperties false with integer keys', {type: 'object', properties: {b: {}, 2: {}, 1: {}}, additionalProperties: false}, [{b: 1, 10: 1, 3: 2}]],
	['patternProperties', {type: 'object', patternProperties: {'^x-': {type: 'number'}}, additionalProperties: false}, [{'x-a': 1}, {'x-a': 'no'}, {y: 1}]],
	['required with empty property schemas', {type: 'object', properties: {a: {}}, required: ['a', 'b-c']}, [{a: 1, 'b-c': 2}, {}, {a: 1}]],
	['required with property schemas', {type: 'object', properties: {name: {type: 'string'}}, required: ['name']}, [{name: 'x'}, {}]],
	['required without properties', {type: 'object', required: ['name']}, [{name: 1}, {other: 1}]],
	['propertyNames', {type: 'object', propertyNames: {pattern: '^[a-z]+$'}}, [{ab: 1}, {ab: 1, Cd: 2}]],
	['items single schema', {type: 'array', items: {type: 'string'}}, [['a', 'b'], ['a', 2, 3]]],
	['items list', {type: 'array', items: [{type: 'string'}, {type: 'number'}]}, [['a', 1, true], [1]]],
	['items list with additionalItems false', {type: 'array', items: [{type: 'string'}], additionalItems: false}, [['a'], ['a', 'b']]],
	['items list with additionalItems schema', {type: 'array', items: [{}], additionalItems: {type: 'number'}}, [['a', 1, 2], ['a', 'b']]],
	['minItems and maxItems', {type: 'array', minItems: 1, maxItems: 2}, [[1], [], [1, 2, 3]]],
	['uniqueItems of strings', {type: 'array', items: {type: 'string'}, uniqueItems: true}, [['a', 'b'], ['a', 'b', 'a']]],
	['uniqueItems of several types', {type: 'array', items: {type: ['string', 'number']}, uniqueItems: true}, [['1', 1], [1, 'a', 1]]],
	['uniqueItems of objects', {type: 'array', uniqueItems: true}, [[{a: 1}, {a: 2}], [{a: 1}, 'x', {a: 1}]]],
	['minLength and maxLength', {type: 'string', minLength: 2, maxLength: 3}, ['ab', 'a', 'abcd', '\u{1F600}\u{1F600}']],
	['pattern', {type: 'string', pattern: '^[a-z]+\\d?$'}, ['abc1', 'ABC']],
	['minimum', {type: 'number', minimum: 0}, [0, -1]],
	['maximum', {type: 'number', maximum: 10}, [10, 11]],
	['exclusiveMinimum boolean', {type: 'number', minimum: 0, exclusiveMinimum: true}, [1, 0]],
	['exclusiveMaximum number', {type: 'number', exclusiveMaximum: 5}, [4, 5]],
	['minProperties and maxProperties', {type: 'object', minProperties: 1, maxProperties: 1}, [{a: 1}, {}, {a: 1, b: 2}]],
	['contains', {type: 'array', contains: {type: 'string', minLength: 2}}, [[1, 'ab'], [1, 'a'], []]],
	['contains with an empty schema', {type: 'array', contains: {}}, [[1], []]],
	['contains in a composite rule', {anyOf: [{type: 'array', contains: {type: 'string'}}, {type: 'number'}]}, [[1, 2], ['a']]],
	['dependencies on properties', {type: 'object', dependencies: {a: ['b'], c: ['d', 'e-f'], g: []}}, [{a: 1, b: 2}, {a: 1}, {c: 1, d: 2}, {g: 1}, {}]],
	['dependencies on a schema', {type: 'object', dependencies: {a: {required: ['b']}, c: {properties: {d: {type: 'string'}}}}}, [{a: 1, b: 1}, {a: 1}, {c: 1, d: 2}, {c: 1, d: 'x'}]],
	['dependencies of both kinds', {type: 'object', dependencies: {s: {properties: {x: {type: 'number'}}}, a: ['b']}}, [{s: 1, x: 'y', a: 1}, {s: 1, x: 'y'}]],
	['dependencies in a composite rule', {anyOf: [{type: 'object', dependencies: {a: ['b']}}, {type: 'string'}]}, [{a: 1}]],
	['anyOf', {anyOf: [{type: 'string'}, {type: 'number', minimum: 1}]}, ['a', 2, 0, true]],
	['anyOf with an empty schema', {anyOf: [{type: 'string'}, {}]}, [1]],
	['oneOf', {oneOf: [{type: 'string'}, {enum: ['a', 1]}]}, [1, 'b', 'a', true]],
	['oneOf with an empty branch', {oneOf: [{type: 'string'}, {description: 'any'}]}, ['a', 1]],
	['allOf', {allOf: [{type: 'string'}, {minLength: 2}]}, ['ab', 'a', 1]],
	['not', {not: {type: 'string'}}, [1, 'a']],
	['if then', {if: {properties: {a: {const: true}}}, then: {required: ['b']}}, [{a: true, b: 1}, {a: true}, {a: false}]],
	['if then else', {type: 'object', if: {required: ['a']}, then: {required: ['b']}, else: {required: ['c']}}, [{a: 1, b: 1}, {a: 1}, {}, {c: 1}]],
	['if then in a composite rule', {anyOf: [{if: {required: ['a']}, then: {required: ['b']}}, {type: 'string'}]}, [{a: 1}]],
	['type and keywords in a composite rule', {anyOf: [{type: ['string', 'null'], enum: ['a']}, {type: 'number'}]}, [true, 'b']],
	['type of the first group in a composite rule', {anyOf: [{type: 'integer', minimum: 2, enum: [3]}, {type: 'string'}]}, [1.5, true]],
	['false schema', {type: 'object', properties: {a: false}}, [{a: 1}, {}]],
	['false schema in a composite rule', {anyOf: [false, {type: 'string'}]}, [1]],
	['empty schema', {}, [1, 'x']],
	['$ref inlined', {definitions: {s: {type: 'string'}}, type: 'array', items: {$ref: '#/definitions/s'}}, [['a'], ['a', 1]]],
	['$ref not inlined in a composite rule', {definitions: {s: {type: 'object', properties: {a: {$ref: '#/definitions/t'}, b: {$ref: '#/definitions/t'}}}, t: {type: 'string'}},
		anyOf: [{$ref: '#/definitions/s'}, {type: 'number'}]}, [{a: 1, b: 2}, {a: 'x'}]],
	['$ref with other keywords', {definitions: {s: {type: 'string'}}, type: 'object', minLength: 5, $ref: '#/definitions/s'}, ['a', {}, 1]],
	['$ref to a pointer into items', {type: 'array', items: [{$defs: {n: {type: 'number'}}, type: 'object', properties: {x: {$ref: '#/items/0/$defs/n'}}}]}, [[{x: 1}], [{x: 'a'}]]],
	['$ref that does not resolve', {type: 'array', items: {$ref: '#/definitions/missing'}}, [[1]]],
	['default of a property', {type: 'object', properties: {a: {type: 'string', default: 'x'}, b: {default: {c: [1]}}}}, [{}, {a: 'y'}]],
	['default of a required property', {type: 'object', properties: {a: {type: 'string', default: 'x'}}, required: ['a']}, [{}]],
	['default of an item', {type: 'array', items: [{default: 'a'}, {default: 'b'}]}, [[], ['x']]],
	['default in a composite rule', {anyOf: [{type: 'object', properties: {a: {default: 1}}}]}, [{}]],
	['default through a reference that is not inlined', {definitions: {o: {type: 'object', properties: {a: {default: 1}, b: {$ref: '#/definitions/s'}}}, s: {type: 'string'}},
		anyOf: [{$ref: '#/definitions/o'}]}, [{}]],
	['default in then', {if: {type: 'object'}, then: {properties: {a: {default: 2}}}}, [{}]],
];
const constructCases = [];
for (const [name, schema, values] of CONSTRUCT_CASES) {
	const validate = ajv.compile(schema);
	for (const value of values) {
		const data = JSON.parse(JSON.stringify(value));
		const valid = validate(data);
		constructCases.push({
			name, schema, data: value, valid,
			errors: (validate.errors || []).map(e => ({
				keyword: e.keyword, message: e.message, params: e.params,
				data: e.data === undefined ? '<undefined>' : JSON.stringify(e.data),
			})),
			result: JSON.stringify(data),
		});
	}
}

const ajvOut = path.join(__dirname, '..', 'ajv', 'testdata', 'rule_option_cases.json');
fs.mkdirSync(path.dirname(ajvOut), {recursive: true});
fs.writeFileSync(path.join(path.dirname(ajvOut), 'construct_cases.json'), JSON.stringify(constructCases, null, '\t') + '\n');
fs.writeFileSync(ajvOut, JSON.stringify(ajvCases, null, '\t') + '\n');
const inlineOut = path.join(__dirname, '..', '..', 'testdata', 'inline_rule_option_cases.json');
fs.writeFileSync(inlineOut, JSON.stringify(inlineCases, null, '\t') + '\n');
const count = ajvCases.reduce((n, r) => n + r.cases.length, 0);
const invalid = ajvCases.reduce((n, r) => n + r.cases.filter(c => !c.valid).length, 0);
console.log(`${ajvCases.length} rules, ${count} option lists (${invalid} invalid), ${inlineCases.length} inline cases`);
