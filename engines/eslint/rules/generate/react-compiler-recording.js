// Helpers shared by the recorders of the React Compiler rules
// (extract-react-compiler-cases.js, record-compiler-ir.js and
// record-babel-scopes.js): loading the installed packages from code
// analyzer's node_modules folder, loading the compiler build of
// build-react-compiler.sh with the plugin's copy of @babel/types, code
// analyzer's ESLint language options for a file, and the steps of
// eslint-plugin-react-hooks 7.1.1's RunReactCompiler.ts (the compiler
// options of the rules, the choice of parser, and the call of
// @babel/core's transformFromAstSync).
//
// Not a script; the recorders require it.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

// ROOT is the folder of the absolute file names that the recorders give
// ESLint and the compiler, as code analyzer gives absolute paths.
const ROOT = '/project';

const COMPILER_COMMIT = '1ddff43c41147b880c22eb363e07aade5a71c5d9';

// COMPILER_OPTIONS of RunReactCompiler.ts, with the values of the feature
// flags of the 7.1.1 build.
const COMPILER_OPTIONS = {
	outputMode: 'lint',
	panicThreshold: 'none',
	flowSuppressions: false,
	environment: {
		validateRefAccessDuringRender: true,
		validateNoSetStateInRender: true,
		validateNoSetStateInEffects: true,
		validateNoJSXInTryStatements: true,
		validateNoImpureFunctionsInRender: true,
		validateStaticComponents: true,
		validateNoFreezingKnownMutableFunctions: true,
		validateNoVoidUseMemo: true,
		validateNoCapitalizedCalls: [],
		validateHooksUsage: true,
		validateNoDerivedComputationsInEffects: true,
		enableUseKeyedState: false,
		enableVerboseNoSetStateInEffect: false,
		validateExhaustiveEffectDependencies: 'off',
	},
};

// installed loads the packages of code analyzer's node_modules folder that
// the recorders use.
function installed(nodeModules) {
	const resolve = (request) => require.resolve(request, {paths: [nodeModules]});
	const eslintDir = path.dirname(resolve('eslint/package.json'));
	const pluginDir = path.dirname(resolve('eslint-plugin-react-hooks/package.json'));
	const pluginModule = require(pluginDir);
	const engineDir = path.dirname(resolve('@salesforce/code-analyzer-eslint-engine/package.json'));
	return {
		resolve,
		eslintApi: require(path.join(eslintDir, 'lib/api.js')),
		eslintParserBabel: require(resolve('@babel/eslint-parser')),
		eslintParserTypeScript: require(resolve('@typescript-eslint/parser')),
		babelCore: require(resolve('@babel/core')),
		babelParser: require(resolve('@babel/parser')),
		hermesParser: require(resolve('hermes-parser')),
		pluginModule,
		plugin: pluginModule.rules ? pluginModule : pluginModule.default,
		pluginVersion: require(path.join(pluginDir, 'package.json')).version,
		presetReact: require.resolve('@babel/preset-react', {paths: [engineDir]}),
	};
}

// UPSTREAM_BUGS are the upstream bugs that package reactcompiler does not
// reproduce and that the recorders can remove from the code they load
// (--without-upstream-bugs), so that a recording gives what upstream's code
// intends. Each bug has replacements for the compiler build ("build",
// dist/index.js) and for the installed plugin's bundle ("bundle",
// cjs/eslint-plugin-react-hooks.development.js): [pattern, replacement,
// number of matches]. A count that differs stops the recorder, so that a
// changed source is noticed.
const UPSTREAM_BUGS = {
	// Program.ts getFunctionName compares parent.get('operator'), a
	// NodePath, with '=' and negates parent.get('computed'), a NodePath,
	// which is always truthy: a function is never named by an assignment,
	// an object property or a default value. The intended tests read the
	// node's operator and computed fields.
	getFunctionName: {
		build: [
			[/parent\.get\("operator"\) === "="/g, 'parent.node.operator === "="', 1],
			[/!parent\.get\("computed"\)/g, '!parent.node.computed', 2],
		],
		bundle: [
			[/parent\.get\('operator'\) === '='/g, "parent.node.operator === '='", 1],
			[/!parent\.get\('computed'\)/g, '!parent.node.computed', 2],
		],
	},
	// HIR.ts validateIdentifierName builds an "Expected a valid identifier
	// name" error for a name that t.isValidIdentifier rejects but does not
	// return it; the reserved-word branch before it returns its error.
	validateIdentifierName: {
		build: [[
			/(const (\w+) = new CompilerError\(\);\s*\2\.pushDiagnostic\(\s*CompilerDiagnostic\.create\(\{\s*category: [^\n]*\n\s*reason: `Expected a valid identifier name`,[\s\S]*?message: "reserved word"\s*\}\)\s*\);)/g,
			'$1\n    return Err($2);', 1,
		]],
		bundle: [[
			/(const (\w+) = new CompilerError\(\);\s*\2\.pushDiagnostic\(CompilerDiagnostic\.create\(\{\s*category: [^\n]*\n\s*reason: `Expected a valid identifier name`,[\s\S]*?message: 'reserved word',\s*\}\)\);)/g,
			'$1\n        return Err($2);', 1,
		]],
	},
	// RunReactCompiler.ts LRUCache.get moves a found entry to the head by
	// copying values[head + i] to values[head + i + 1] for increasing i,
	// which fills those slots with copies of the old head, and counts the
	// copies from the entry's absolute index rather than its distance from
	// the head. The intended move shifts the entries between the head and
	// the found entry one slot back, keeping their order.
	// InferMutationAliasingRanges.ts AliasingState.mutate stops at the
	// first forward edge of a node whose index is not before the mutation
	// (break), as if the edges were sorted by index. They are not: the edge
	// from the operand of a phi to the phi, when the operand comes from a
	// later block (a loop's back edge), is added at the end of that block
	// with the earlier index of the phi. A mutation then does not reach the
	// phi when the operand has a later edge, such as a capture after the
	// mutation. The loops over the node's other edges skip only the edges
	// at or after the mutation (continue), and so does the intended loop
	// over the forward edges.
	edgeOrder: {
		build: [[
			/(for \(const edge of node\.edges\) \{\n\s*if \(edge\.index >= index\) \{\n\s*)break;/g,
			'$1continue;', 1,
		]],
		bundle: [[
			/(for \(const edge of node\.edges\) \{\n\s*if \(edge\.index >= index\) \{\n\s*)break;/g,
			'$1continue;', 1,
		]],
	},
	// ValidateNoRefAccessInRender.ts validates a function expression or
	// object method with the environment of the enclosing function; the
	// nested validation's iterations call env.resetChanged(), which clears
	// the changes that the enclosing function's current iteration made
	// before it. That iteration can then end as if nothing had changed, and
	// the enclosing function stops iterating before its types are complete.
	// The intended fixpoint keeps the enclosing iteration's flag and sets
	// it when the nested validation changed the environment.
	refAccessChangeReset: {
		build: [
			[/(const widenedValue = joinRefAccessTypes\(value, cur != null \? cur : \{ kind: "None" \}\);\n\s*if \([^\n]*\) \{\n\s*__privateSet\(this, _changed, true\);)/g,
				'$1\n      this.changeCount = (this.changeCount || 0) + 1;', 1],
			[/(const innerErrors = new CompilerError\(\);\n)(\s*)(const result = validateNoRefAccessInRenderImpl\(\n\s*instr\.value\.loweredFunc\.func,\n\s*env,\n\s*innerErrors\n\s*\);)/g,
				'$1$2const outerChanged = env.hasChanged();\n$2const changesBefore = env.changeCount || 0;\n$2$3\n$2if (outerChanged || (env.changeCount || 0) !== changesBefore) {\n$2  __privateSet(env, _changed, true);\n$2}', 1],
		],
		bundle: [
			[/(__classPrivateFieldSet\(this, _Env_changed, true, "f"\);)/g,
				'$1\n            this.changeCount = (this.changeCount || 0) + 1;', 1],
			[/(const innerErrors = new CompilerError\(\);\n)(\s*)(const result = validateNoRefAccessInRenderImpl\(instr\.value\.loweredFunc\.func, env, innerErrors\);)/g,
				'$1$2const outerChanged = env.hasChanged();\n$2const changesBefore = env.changeCount || 0;\n$2$3\n$2if (outerChanged || (env.changeCount || 0) !== changesBefore) {\n$2    __classPrivateFieldSet(env, _Env_changed, true, "f");\n$2}', 1],
		],
	},
	// OutlineJsx.ts outlineJsxImpl stores the replacement instructions of a
	// group of JSX elements under the id of the group's last element, and
	// then rebuilds the block by looking up index + 1 for each instruction,
	// as if instruction ids were the indexes plus one. That holds only in
	// the function's first block: in a later block the replacement is lost
	// while the outlined component stays registered, or an unrelated
	// instruction whose index + 1 equals the key is replaced. The intended
	// lookup uses the instruction's id.
	outlineJsxRewriteIndex: {
		build: [[/const id = i \+ 1;/g, 'const id = block.instructions[i].id;', 1]],
		bundle: [[/const id = i \+ 1;/g, 'const id = block.instructions[i].id;', 1]],
	},
	// CodegenReactiveFunction.ts builds an object method with
	// t.objectMethod('method', key, params, body, false): computed is
	// always false, also for a method with a computed key. The method
	// [x]() {} becomes x() {}, and a computed key that is not an
	// identifier or a literal ([a.b]() {}) fails the builder's check of
	// the key, a TypeError that drops the function's diagnostics. The
	// intended call passes whether the key is computed, as the object
	// property beside it does.
	objectMethodComputed: {
		build: [[
			/(const babelNode = \w+\.objectMethod\(\n\s*"method",\n\s*key2,\n\s*fn\.params,\n\s*fn\.body,\n\s*)false/g,
			'$1property.key.kind === "computed"', 1,
		]],
		bundle: [[
			/(const babelNode = libExports\$1\.objectMethod\('method', key, fn\.params, fn\.body, )false\)/g,
			"$1property.key.kind === 'computed')", 1,
		]],
	},
	// ValidateSourceLocations.ts collectGeneratedLocations reads
	// node.loc.start.line of every generated node with a truthy loc. Codegen
	// gives an identifier the location of its place, which can be the
	// compiler's GeneratedSource symbol; the symbol is truthy and has no
	// start, so the validation throws a TypeError, which drops the
	// function's diagnostics. The intended check skips a location that is
	// not an object, as for a node without one.
	validateSourceLocationsGenerated: {
		build: [[
			/(function collectGeneratedLocations\(node\) \{\n\s*if \(node\.loc)\)/g,
			"$1 && typeof node.loc === 'object')", 1,
		]],
		bundle: [[
			/(function collectGeneratedLocations\(node\) \{\n\s*if \(node\.loc)\)/g,
			"$1 && typeof node.loc === 'object')", 1,
		]],
	},
	LRUCache: {
		build: [],
		bundle: [[
			/for \(let i = 0; i < Math\.min\(idx, len - 1\); i\+\+\) \{\n\s*__classPrivateFieldGet\(this, _LRUCache_values, "f"\)\[\(__classPrivateFieldGet\(this, _LRUCache_headIdx, "f"\) \+ i \+ 1\) % len\] =\n\s*__classPrivateFieldGet\(this, _LRUCache_values, "f"\)\[\(__classPrivateFieldGet\(this, _LRUCache_headIdx, "f"\) \+ i\) % len\];\n\s*\}/g,
			'const values = __classPrivateFieldGet(this, _LRUCache_values, "f");\n' +
			'        const head = __classPrivateFieldGet(this, _LRUCache_headIdx, "f");\n' +
			'        for (let i = (idx - head + len) % len; i > 0; i--) {\n' +
			'            values[(head + i) % len] = values[(head + i - 1) % len];\n' +
			'        }', 1,
		]],
	},
};

// upstreamBugsOption reads a --without-upstream-bugs[=<name>,...] argument
// at the front of args (removing it) and returns the names of the bugs to
// remove: all of UPSTREAM_BUGS without a list, none without the argument.
function upstreamBugsOption(args) {
	const flag = '--without-upstream-bugs';
	if (args.length === 0 || !(args[0] === flag || args[0].startsWith(flag + '='))) {
		return [];
	}
	const arg = args.shift();
	const names = arg === flag ? Object.keys(UPSTREAM_BUGS) : arg.slice(flag.length + 1).split(',');
	for (const name of names) {
		if (!(name in UPSTREAM_BUGS)) {
			throw new Error(`unknown upstream bug ${name}; known: ${Object.keys(UPSTREAM_BUGS).join(', ')}`);
		}
	}
	return names;
}

// removeUpstreamBugs applies the replacements of the named bugs for target
// ("build" or "bundle") to src.
function removeUpstreamBugs(src, target, names) {
	for (const name of names) {
		for (const [pattern, replacement, count] of UPSTREAM_BUGS[name][target]) {
			const found = (src.match(pattern) || []).length;
			if (found !== count) {
				throw new Error(`${name}: ${pattern} matches ${found} times in the ${target}, expected ${count}`);
			}
			src = src.replace(pattern, replacement);
		}
	}
	return src;
}

// compileModule compiles JavaScript source as the CommonJS module file.
function compileModule(src, file) {
	const m = new Module(file, null);
	m.filename = file;
	m.paths = Module._nodeModulePaths(path.dirname(file));
	m._compile(src, file);
	return m.exports;
}

// loadCompiler loads dist/index.js of the build, without the named
// upstream bugs (UPSTREAM_BUGS). The build keeps @babel/types external; it
// gets the copy that the installed plugin's bundle contains
// (babel/generate/babel-types-load.js of package reactcompiler), which
// differs from the installed @babel/types 7.29.7 (for example, its
// RegExpLiteral builder rejects the flags d and v), so that the compiler's
// predicates and builders behave as in the installed plugin. The module
// also exports counters(), which returns the values of the compiler's
// process-wide counters: typeCounter (Types.ts makeType) and nextAnonId
// (ObjectShape.ts, the numbers of the generated shape ids that the printer
// shows as <generated_N>).
function loadCompiler(nodeModules, dist, withoutBugs = []) {
	const bundledTypes = require('../reactcompiler/babel/generate/babel-types-load.js').loadBundled(nodeModules);
	// A module id that no file has, under which the bundled copy is cached.
	const babelTypes = path.join(path.dirname(path.resolve(dist)), '@babel-types-of-the-plugin-bundle.js');
	const typesModule = new Module(babelTypes, null);
	typesModule.filename = babelTypes;
	typesModule.loaded = true;
	typesModule.exports = bundledTypes;
	Module._cache[babelTypes] = typesModule;
	const realResolve = Module._resolveFilename;
	Module._resolveFilename = function (request, ...args) {
		if (request === '@babel/types') {
			return babelTypes;
		}
		return realResolve.call(this, request, ...args);
	};
	const file = path.resolve(dist);
	let src = removeUpstreamBugs(fs.readFileSync(file, 'utf8'), 'build', withoutBugs);
	src += '\nmodule.exports.counters = () => ({typeCounter, nextAnonId});\n';
	return compileModule(src, file);
}

// loadPlugin loads the installed plugin's development bundle (the one its
// index.js loads when NODE_ENV is not "production") without the named
// upstream bugs.
function loadPlugin(nodeModules, withoutBugs) {
	const resolve = (request) => require.resolve(request, {paths: [nodeModules]});
	const pluginDir = path.dirname(resolve('eslint-plugin-react-hooks/package.json'));
	const file = path.join(pluginDir, 'cjs/eslint-plugin-react-hooks.development.js');
	return compileModule(removeUpstreamBugs(fs.readFileSync(file, 'utf8'), 'bundle', withoutBugs), file);
}

const languageOptionsTable = JSON.parse(fs.readFileSync(path.join(__dirname, '../../language_options.json'), 'utf8'));

// eslintLanguageOptions returns the ESLint parser ("babel" or
// "typescript") and language options of code analyzer's base configuration
// for a file name: @babel/eslint-parser with @babel/preset-react (as
// extract-react-rule-cases.js configures it), or @typescript-eslint/parser
// without projectService.
function eslintLanguageOptions(packages, filename) {
	const ext = path.extname(filename).toLowerCase();
	const options = languageOptionsTable[ext] || languageOptionsTable['.js'];
	if (options.parser === 'typescript-eslint/parser') {
		return {
			parser: 'typescript',
			languageOptions: {
				ecmaVersion: options.ecmaVersion,
				sourceType: options.sourceType,
				parser: packages.eslintParserTypeScript,
				parserOptions: {...options.parserOptions, projectService: undefined},
			},
		};
	}
	return {
		parser: 'babel',
		languageOptions: {
			ecmaVersion: options.ecmaVersion,
			sourceType: options.sourceType,
			parser: packages.eslintParserBabel,
			parserOptions: {
				...options.parserOptions,
				sourceType: undefined,
				babelOptions: {...options.parserOptions.babelOptions, configFile: false, presets: [packages.presetReact]},
			},
		},
	};
}

// compilerParserOf returns the parser that the rules use for a file name:
// "babel" (@babel/parser) for .ts and .tsx, "hermes" otherwise.
function compilerParserOf(filename) {
	return filename.endsWith('.tsx') || filename.endsWith('.ts') ? 'babel' : 'hermes';
}

// parseForCompiler parses a file as RunReactCompiler.ts does. It throws
// the parser's error.
function parseForCompiler(packages, filename, code) {
	if (compilerParserOf(filename) === 'babel') {
		return packages.babelParser.parse(code, {
			sourceFilename: filename,
			sourceType: 'unambiguous',
			plugins: ['typescript', 'jsx'],
		});
	}
	return packages.hermesParser.parse(code, {
		babel: true,
		enableExperimentalComponentSyntax: true,
		sourceFilename: filename,
		sourceType: 'module',
	});
}

// transformOptions are the options of RunReactCompiler.ts's call of
// transformFromAstSync, with the given plugins.
function transformOptions(filename, plugins) {
	return {
		filename,
		highlightCode: false,
		retainLines: true,
		plugins,
		sourceType: 'module',
		configFile: false,
		babelrc: false,
	};
}

// compilerOptions merges a rule's options over COMPILER_OPTIONS as
// RunReactCompiler.ts does, before parsePluginOptions.
function compilerOptions(userOpts) {
	return {
		...COMPILER_OPTIONS,
		...userOpts,
		environment: {...COMPILER_OPTIONS.environment, ...(userOpts.environment || {})},
	};
}

const INPUT = /\.(js|jsx|mjs|cjs|ts|tsx)$/;

// listSources returns the source files below a folder (or the file itself)
// with names relative to it, sorted.
function listSources(folder) {
	if (!fs.statSync(folder).isDirectory()) {
		return [path.basename(folder)];
	}
	const files = [];
	const walk = (dir) => {
		for (const entry of fs.readdirSync(dir, {withFileTypes: true})) {
			const full = path.join(dir, entry.name);
			if (entry.isDirectory()) {
				walk(full);
			} else if (INPUT.test(entry.name)) {
				files.push(path.relative(folder, full).split(path.sep).join('/'));
			}
		}
	};
	walk(folder);
	return files.sort();
}

module.exports = {
	ROOT,
	COMPILER_COMMIT,
	COMPILER_OPTIONS,
	installed,
	UPSTREAM_BUGS,
	upstreamBugsOption,
	removeUpstreamBugs,
	loadCompiler,
	loadPlugin,
	eslintLanguageOptions,
	compilerParserOf,
	parseForCompiler,
	transformOptions,
	compilerOptions,
	listSources,
};
