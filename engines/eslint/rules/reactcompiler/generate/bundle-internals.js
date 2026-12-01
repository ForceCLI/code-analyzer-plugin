'use strict';
// Loads the installed eslint-plugin-react-hooks bundle with its internal
// functions and constants exported, so that recorders can call the
// compiler's own code with the dependencies the bundle requires (zod 4.4.3,
// zod-validation-error 4.0.2 and the bundled @babel/code-frame).
//
// Usage: const rc = require('./bundle-internals.js')(nodeModules, withoutBugs);
// where nodeModules is code analyzer's node_modules folder and withoutBugs
// (optional) names upstream bugs to remove from the bundle first
// (UPSTREAM_BUGS of rules/generate/react-compiler-recording.js).
const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

const NAMES = [
	'CompilerError', 'CompilerDiagnostic', 'CompilerErrorDetail', 'ErrorCategory', 'ErrorSeverity',
	'CompilerSuggestionOperation', 'LintRulePreset', 'LintRules', 'getRuleForCategory', 'libExports',
	'GeneratedSource', 'Effect', 'ValueKind', 'ValueReason', 'BUILTIN_SHAPES', 'DEFAULT_SHAPES',
	'DEFAULT_GLOBALS', 'DefaultMutatingHook', 'DefaultNonmutatingHook', 'installTypeConfig',
	'getReanimatedModuleType', 'TypeSchema', 'defaultModuleTypeProvider', 'EnvironmentConfigSchema',
	'parseEnvironmentConfig', 'validateEnvironmentConfig', 'tryParseExternalFunction', 'parsePluginOptions',
	'parseTargetConfig', 'defaultOptions', 'COMPILER_OPTIONS', 'Environment', 'runReactCompilerImpl',
	'isHookName$2', 'v4', 'v4$1', 'InstrumentationSchema', 'ExternalFunctionSchema', 'HookSchema',
	'DynamicGatingOptionsSchema', 'CustomOptOutDirectiveSchema', 'CompilerReactTargetSchema',
	'getHookKindForType', 'typeEquals', 'REANIMATED_MODULE_NAME', 'LRUCache',
];
// Module-level counters, read through functions because they change.
const COUNTERS = ['typeCounter', 'nextAnonId'];

module.exports = function load(nodeModules, withoutBugs = []) {
	const file = path.join(nodeModules, 'eslint-plugin-react-hooks/cjs/eslint-plugin-react-hooks.development.js');
	let src = fs.readFileSync(file, 'utf8');
	if (withoutBugs.length > 0) {
		src = require('../../generate/react-compiler-recording.js').removeUpstreamBugs(src, 'bundle', withoutBugs);
	}
	const marker = 'module.exports = plugin;';
	if (!src.includes(marker)) {
		throw new Error('unexpected bundle: no "' + marker + '"');
	}
	src = src.replace(marker, marker + '\nmodule.exports.__internals = {' +
		NAMES.map(n => JSON.stringify(n) + ': ' + n).join(', ') + ', ' +
		COUNTERS.map(n => JSON.stringify(n) + ': () => ' + n).join(', ') + ', ' +
		// The private slots and head index of an LRUCache.
		'"lruValues": (c) => __classPrivateFieldGet(c, _LRUCache_values, "f"), ' +
		'"lruHead": (c) => __classPrivateFieldGet(c, _LRUCache_headIdx, "f")};');
	const m = new Module(file, null);
	m.filename = file;
	m.paths = Module._nodeModulePaths(path.dirname(file));
	process.env.NODE_ENV = process.env.NODE_ENV || 'development';
	m._compile(src, file);
	return m.exports.__internals;
};
