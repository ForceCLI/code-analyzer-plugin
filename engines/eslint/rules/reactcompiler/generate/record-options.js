#!/usr/bin/env node
// Records the React Compiler's option parsing from the installed
// eslint-plugin-react-hooks bundle (zod 4.4.3, zod-validation-error 4.0.2),
// as the expected values of the Go tests of options.go and
// environment_config.go:
//
//   - "defaults": the compiler's defaultOptions;
//   - "lint": the options the plugin's rules give the compiler when a rule
//     has no options (COMPILER_OPTIONS merged as runReactCompilerImpl
//     merges them, then parsePluginOptions);
//   - "plugin": rule options (context.options[0]) merged the same way and
//     parsed, with the parsed options or the error parsePluginOptions throws;
//   - "zod": inputs of the schemas that parse options, with the issues of
//     the ZodError, its toString() and the message of zod-validation-error's
//     fromZodError;
//   - "validate": validateEnvironmentConfig and tryParseExternalFunction.
//
// Usage:
//   node record-options.js <node_modules folder> <output file>
//
// <node_modules folder> is code analyzer's node_modules folder. Inputs are
// written as JSON text so that the Go tests read objects with their keys
// in order.

'use strict';

const fs = require('node:fs');

const [nodeModules, outputFile] = process.argv.slice(2);
if (!nodeModules || !outputFile) {
	console.error('usage: node record-options.js <node_modules folder> <output file>');
	process.exit(2);
}

const rc = require('./bundle-internals.js')(nodeModules);
const {fromZodError} = rc['v4$1'];

function serializeValue(v) {
	if (v === undefined) {
		return {undefined: true};
	}
	if (typeof v === 'function') {
		return {function: true};
	}
	if (v instanceof Map) {
		return {map: [...v.entries()].map(([k, x]) => [k, serializeValue(x)])};
	}
	if (Array.isArray(v)) {
		return v.map(serializeValue);
	}
	if (v !== null && typeof v === 'object') {
		const out = {};
		for (const [k, x] of Object.entries(v)) {
			out[k] = serializeValue(x);
		}
		return out;
	}
	return v;
}

function serializeError(e) {
	if (!(e instanceof rc.CompilerError)) {
		return {thrown: String(e)};
	}
	return {
		message: e.message,
		details: e.details.map(d => ({
			category: d.category,
			reason: d.reason,
			description: d.description ?? null,
			loc: d.loc ?? null,
		})),
	};
}

function mergeLikeThePlugin(userOpts) {
	return Object.assign(Object.assign(Object.assign({}, rc.COMPILER_OPTIONS), userOpts), {
		environment: Object.assign(Object.assign({}, rc.COMPILER_OPTIONS.environment), userOpts.environment),
	});
}

const pluginCases = [
	'{}',
	'{"compilationMode": "ALL"}',
	'{"compilationMode": "bogus", "panicThreshold": "ALL_ERRORS"}',
	'{"noEmit": "Yes", "unknownOption": 1, "logger": null}',
	'{"target": "18"}',
	'{"target": "20"}',
	'{"target": 19}',
	'{"target": null}',
	'{"target": []}',
	'{"target": {"kind": "donotuse_meta_internal"}}',
	'{"target": {"kind": "donotuse_meta_internal", "runtimeModule": "x"}}',
	'{"target": {"kind": "other"}}',
	'{"target": {"kind": "donotuse_meta_internal", "runtimeModule": 1}}',
	'{"gating": null}',
	'{"gating": {"source": "a", "importSpecifierName": "b"}}',
	'{"gating": {"source": 1}}',
	'{"gating": "a"}',
	'{"gating": []}',
	'{"dynamicGating": {"source": "m"}}',
	'{"dynamicGating": {"source": 2}}',
	'{"dynamicGating": "x"}',
	'{"dynamicGating": null}',
	'{"customOptOutDirectives": ["use no x"]}',
	'{"customOptOutDirectives": null}',
	'{"customOptOutDirectives": [1, "a", true]}',
	'{"customOptOutDirectives": "a"}',
	'{"customOptOutDirectives": {}}',
	'{"environment": null}',
	'{"environment": "ab"}',
	'{"environment": [true]}',
	'{"environment": {"validateHooksUsage": false}}',
	'{"environment": {"validateHooksUsage": "x"}}',
	'{"environment": {"customHooks": {}}}',
	'{"environment": {"customHooks": {}, "validateExhaustiveEffectDependencies": "bad", "validateHooksUsage": "x"}}',
	'{"environment": {"validateExhaustiveEffectDependencies": "all"}}',
	'{"environment": {"validateExhaustiveEffectDependencies": "ALL"}}',
	'{"environment": {"customMacros": ["a", 1]}}',
	'{"environment": {"enableEmitInstrumentForget": {"fn": {"source": "a", "importSpecifierName": "b"}, "gating": null, "globalGating": null}}}',
	'{"environment": {"moduleTypeProvider": "x", "flowTypeProvider": null}}',
	'{"target": "20", "gating": 1}',
	'{"gating": 1, "target": "20"}',
	'{"environment": {"enableForest": 1}, "target": "20"}',
	'{"sources": ["src"], "eslintSuppressionRules": ["a"], "flowSuppressions": true, "outputMode": "CLIENT"}',
	'{"panicThreshold": "\\u0130\\u03a3"}',
	'{"panicThreshold": "A\\u03a3 \\u03a3B \\u03a3"}',
];

const plugin = pluginCases.map(input => {
	const userOpts = JSON.parse(input);
	try {
		return {input, options: serializeValue(rc.parsePluginOptions(mergeLikeThePlugin(userOpts)))};
	} catch (e) {
		return {input, error: serializeError(e)};
	}
});

const ext = '{"source": "a", "importSpecifierName": "b"}';
const zodCases = {
	EnvironmentConfigSchema: [
		'{}',
		'{"foo": 1}',
		'1',
		'null',
		'[]',
		'"x"',
		'{"validateHooksUsage": "x"}',
		'{"validateHooksUsage": null}',
		'{"validateHooksUsage": 1}',
		'{"validateHooksUsage": []}',
		'{"validateHooksUsage": {}}',
		'{"customHooks": {}}',
		'{"customHooks": null}',
		'{"customHooks": []}',
		'{"customMacros": ["a", 1]}',
		'{"customMacros": "a"}',
		'{"customMacros": null}',
		'{"validateExhaustiveEffectDependencies": "bad"}',
		'{"validateExhaustiveEffectDependencies": 1}',
		'{"validateExhaustiveEffectDependencies": null}',
		'{"enableResetCacheOnSourceFileChanges": "x"}',
		'{"enableResetCacheOnSourceFileChanges": null}',
		'{"enableEmitHookGuards": {}}',
		'{"enableEmitHookGuards": ' + ext + '}',
		'{"enableEmitHookGuards": "x"}',
		'{"enableEmitHookGuards": []}',
		'{"enableEmitInstrumentForget": {"fn": ' + ext + ', "gating": null, "globalGating": null}}',
		'{"enableEmitInstrumentForget": {"fn": ' + ext + ', "gating": null, "globalGating": "g"}}',
		'{"enableEmitInstrumentForget": {"fn": ' + ext + ', "gating": ' + ext + ', "globalGating": null}}',
		'{"enableEmitInstrumentForget": {"fn": 1}}',
		'{"enableEmitInstrumentForget": {"fn": ' + ext + '}}',
		'{"enableEmitInstrumentForget": {"fn": ' + ext + ', "gating": {"source": 1}, "globalGating": null}}',
		'{"enableEmitInstrumentForget": {"fn": ' + ext + ', "gating": null, "globalGating": 2}}',
		'{"enableEmitInstrumentForget": 3}',
		'{"moduleTypeProvider": "x", "flowTypeProvider": {"a": 1}}',
		'{"validateNoCapitalizedCalls": [1, "A", true]}',
		'{"validateNoCapitalizedCalls": []}',
		'{"validateBlocklistedImports": "x"}',
		'{"validateNoVoidUseMemo": 1, "customHooks": 1, "enableForest": "a"}',
		'{"customMacros": [1, 2, 3], "validateBlocklistedImports": [null]}',
	],
	ExternalFunctionSchema: [ext, '{}', '{"source": 1, "importSpecifierName": null}', '1', 'null', '[]', '"s"', 'true'],
	InstrumentationSchema: [
		'{"fn": ' + ext + ', "gating": null, "globalGating": null}',
		'{"fn": ' + ext + ', "gating": ' + ext + ', "globalGating": null}',
		'{}',
		'{"fn": null, "gating": null, "globalGating": null}',
	],
	DynamicGatingOptionsSchema: ['{"source": "x"}', '{}', '{"source": false}', '"x"', 'null'],
	CustomOptOutDirectiveSchema: ['null', '["a"]', '[1, "a", true]', '"a"', '{}', '[[1]]'],
	CompilerReactTargetSchema: [
		'"17"', '"19"', '"20"', '19', 'null', '[]', '{}',
		'{"kind": "donotuse_meta_internal"}',
		'{"kind": "x"}',
		'{"kind": "donotuse_meta_internal", "runtimeModule": 1}',
		'{"kind": 1, "runtimeModule": 1}',
	],
};

const zod = [];
for (const [schema, inputs] of Object.entries(zodCases)) {
	for (const input of inputs) {
		const result = rc[schema].safeParse(JSON.parse(input));
		if (result.success) {
			zod.push({schema, input, data: serializeValue(result.data)});
		} else {
			zod.push({
				schema,
				input,
				issues: JSON.stringify(result.error.issues),
				string: result.error.toString(),
				fromZodError: String(fromZodError(result.error)),
			});
		}
	}
}

const validate = [];
for (const input of ['{}', '{"validateHooksUsage": "x"}', '{"customHooks": {}, "customMacros": [1]}']) {
	try {
		validate.push({function: 'validateEnvironmentConfig', input, result: serializeValue(rc.validateEnvironmentConfig(JSON.parse(input)))});
	} catch (e) {
		validate.push({function: 'validateEnvironmentConfig', input, error: serializeError(e)});
	}
}
for (const input of [ext, '{"source": 1}', 'null']) {
	try {
		validate.push({function: 'tryParseExternalFunction', input, result: serializeValue(rc.tryParseExternalFunction(JSON.parse(input)))});
	} catch (e) {
		validate.push({function: 'tryParseExternalFunction', input, error: serializeError(e)});
	}
}

const out = {
	defaults: serializeValue(rc.defaultOptions),
	lint: serializeValue(rc.parsePluginOptions(mergeLikeThePlugin({}))),
	plugin,
	zod,
	validate,
};
fs.writeFileSync(outputFile, JSON.stringify(out, null, '\t') + '\n');
console.error(`${plugin.length} plugin cases, ${zod.length} zod cases, ${validate.length} validate cases`);
