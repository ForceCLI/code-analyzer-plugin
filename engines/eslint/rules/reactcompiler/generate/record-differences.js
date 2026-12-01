#!/usr/bin/env node
// Records the documented differences between the port and the installed
// eslint-plugin-react-hooks 7.1.1 that come from upstream bugs the port
// does not reproduce (UPSTREAM_BUGS of
// rules/generate/react-compiler-recording.js), as testdata/differences.json
// of package reactcompiler:
//
//   - for each case below, the messages of the installed plugin
//     ("upstream") and of the installed plugin with the case's bug removed
//     ("messages", what the port reports), linted as
//     extract-react-compiler-cases.js lints: ESLint 9.39.5's Linter, the 26
//     compiler rules and component-hook-factories turned on, the
//     compiler rules with the case's options (none unless the case gives
//     them), and code analyzer's parser for the file name;
//   - for LRUCache, the slots of RunReactCompiler.ts's LRUCache after each
//     of a sequence of operations, with the bundle's class ("upstream") and
//     with the bug removed ("port").
//
// The recorded fixtures and plugin tests (testdata/fixtures.json and
// testdata/plugin-tests.json) give the same messages with and without the
// bugs removed (extract-react-compiler-cases.js --without-upstream-bugs),
// so the cases here were written to show each difference.
//
// Usage:
//   node record-differences.js <node_modules folder> <output file>

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const rec = require('../../generate/react-compiler-recording.js');
const loadInternals = require('./bundle-internals.js');

const [nodeModules, outputFile] = process.argv.slice(2);
if (!nodeModules || !outputFile) {
	console.error('usage: node record-differences.js <node_modules folder> <output file>');
	process.exit(2);
}

const DIFFERENCES = {
	getFunctionName: 'Program.ts getFunctionName compares parent.get(\'operator\'), a NodePath, with \'=\' and negates ' +
		'parent.get(\'computed\'), a NodePath, so upstream never names a function by an assignment, an object property ' +
		'or a default value, and compilationMode "infer" does not compile such a function as a component or hook; the ' +
		'port reads the node\'s operator and computed fields, as the code intends, and compiles it',
	validateIdentifierName: 'HIR.ts validateIdentifierName builds an "Expected a valid identifier name" error for a name ' +
		'that t.isValidIdentifier rejects (yield, await) but does not return it, so upstream lowers the function; the ' +
		'port returns the error, as the code intends, and makeIdentifierName throws it, so the function is not ' +
		'compiled and reports only that error, whose location is the generated source, which no rule reports',
	edgeOrder: 'InferMutationAliasingRanges.ts AliasingState.mutate stops at the first forward edge of a node whose ' +
		'index is not before the mutation (break), as if the edges were sorted by index; but the edge from a phi ' +
		'operand that comes from a later block (a loop\'s back edge) to the phi is added at the end of that block with ' +
		'the phi\'s earlier index, so a mutation does not reach the phi when the operand has a later edge, such as a ' +
		'read after the mutation. Upstream then misses what the phi flows into: here the function that reassigns a ' +
		'global, which the mutation of the array reaches through the phi, and whose error is reported only when the ' +
		'function is reached. The port skips only the edges at or after the mutation, as the loops over the node\'s ' +
		'other edges do, and reports the error',
	refAccessChangeReset: 'ValidateNoRefAccessInRender.ts validates a function expression or object method with the ' +
		'environment of the enclosing function, and the nested validation calls env.resetChanged() at the start of each of ' +
		'its iterations, which clears the changes that the enclosing function\'s current iteration made before it. That ' +
		'iteration can then end as if nothing had changed, and the enclosing function stops iterating before its types ' +
		'are complete: here a ref reaches the variable read at the top of the loop only on the fourth iteration, and an ' +
		'unrelated function expression in the loop body stops the iterations after the second, so upstream reports ' +
		'nothing. The port keeps the enclosing iteration\'s flag and sets it when the nested validation changed the ' +
		'environment, as a fixpoint iteration intends, and reports the read of the ref value',
	outlineJsxRewriteIndex: 'OutlineJsx.ts outlineJsxImpl stores the replacement instructions of a group of JSX ' +
		'elements under the id of the group\'s last element and rebuilds the block by looking up index + 1 for each ' +
		'instruction, as if instruction ids were the indexes plus one, which holds only in a function\'s first block. In ' +
		'a later block the replacement is lost while the outlined component stays registered, or, as here, an unrelated ' +
		'instruction whose index + 1 equals the key is replaced: the load of i.b disappears, codegen throws "No value ' +
		'found for temporary", and that invariant replaces the hooks error of the function. The port looks the ' +
		'replacement up by the instruction\'s id, as the code intends, and reports the hooks error. The rules run with ' +
		'the option environment.enableJsxOutlining',
	objectMethodComputed: 'CodegenReactiveFunction.ts builds an object method with t.objectMethod(\'method\', key, ' +
		'params, body, false), so computed is false also for a method with a computed key. For a computed key that ' +
		'is not an identifier or a literal, such as [props.key](), the builder\'s check of the key throws a ' +
		'TypeError; the compiler logs it as a PipelineError, which no rule reports, and the diagnostics of the ' +
		'function are lost, here the hooks error of a conditional hook call. The port passes whether the key is ' +
		'computed, as the object property beside it does, and reports the hooks error',
	validateSourceLocationsGenerated: 'ValidateSourceLocations.ts, which runs after codegen with the option ' +
		'environment.validateSourceLocations, reads node.loc.start.line of every generated node whose loc is truthy. ' +
		'Codegen gives an identifier the location of its place, which can be the compiler\'s GeneratedSource symbol, ' +
		'here for the reassignment of the destructured props; the symbol is truthy and has no start, so the ' +
		'validation throws a TypeError, a PipelineError that no rule reports, and the diagnostics of the function are ' +
		'lost, here the validation\'s own todo errors. The port skips a GeneratedSource location as ' +
		'it skips a node without a location, and reports them',
	LRUCache: 'RunReactCompiler.ts LRUCache.get copies values[head + i] to values[head + i + 1] for increasing i, so ' +
		'the slots between the head and the found entry become copies of the old head, and it counts the copies from ' +
		'the found entry\'s index rather than its distance from the head; the port moves the found entry to the head ' +
		'and the entries before it one slot back, as the code intends. The cache only saves compiler runs, so no ' +
		'message changes',
};

const CASES = [
	{
		bug: 'getFunctionName',
		name: 'a function assigned to a hook name is compiled as a hook',
		filename: 'assignment.js',
		code: [
			'function Component() {',
			'  return <div />;',
			'}',
			'let useFoo;',
			'useFoo = function (cond) {',
			'  if (cond) {',
			'    useState();',
			'  }',
			'};',
			'',
		].join('\n'),
	},
	{
		bug: 'getFunctionName',
		name: 'a function assigned to a member of a component name is compiled as a hook',
		filename: 'member-assignment.js',
		code: [
			'function Component() {',
			'  return <div />;',
			'}',
			'Component.useFoo = (cond) => {',
			'  if (cond) {',
			'    useState();',
			'  }',
			'};',
			'',
		].join('\n'),
	},
	{
		bug: 'getFunctionName',
		name: 'a compound assignment does not name a function',
		filename: 'compound-assignment.js',
		code: [
			'function Component() {',
			'  return <div />;',
			'}',
			'let useFoo;',
			'useFoo ||= function (cond) {',
			'  if (cond) {',
			'    useState();',
			'  }',
			'};',
			'',
		].join('\n'),
		same: true,
	},
	{
		bug: 'getFunctionName',
		name: 'an object property names a function',
		filename: 'property.js',
		code: [
			'function Component() {',
			'  return <div />;',
			'}',
			'const hooks = {',
			'  useFoo: function (cond) {',
			'    if (cond) {',
			'      useState();',
			'    }',
			'  },',
			'};',
			'',
		].join('\n'),
	},
	{
		bug: 'getFunctionName',
		name: 'a computed object property does not name a function',
		filename: 'computed-property.js',
		code: [
			'function Component() {',
			'  return <div />;',
			'}',
			'const hooks = {',
			'  [useFoo]: function (cond) {',
			'    if (cond) {',
			'      useState();',
			'    }',
			'  },',
			'};',
			'',
		].join('\n'),
		same: true,
	},
	{
		bug: 'getFunctionName',
		name: 'a default value names a function',
		filename: 'default-value.tsx',
		code: [
			'function Component() {',
			'  return <div />;',
			'}',
			'function f({useFoo = (cond: boolean) => {',
			'  if (cond) {',
			'    useState();',
			'  }',
			'}}) {}',
			'',
		].join('\n'),
	},
	{
		bug: 'validateIdentifierName',
		name: 'a variable named yield stops the compilation of its function',
		filename: 'yield.ts',
		code: [
			'function useFoo(cond: boolean) {',
			'  var yield = 1;',
			'  if (cond) {',
			'    useState();',
			'  }',
			'  return yield;',
			'}',
			'',
		].join('\n'),
	},
	{
		bug: 'validateIdentifierName',
		name: 'a variable named await stops the compilation of its function',
		filename: 'await.ts',
		code: [
			'function useFoo(cond: boolean) {',
			'  var await = 1;',
			'  if (cond) {',
			'    useState();',
			'  }',
			'  return await;',
			'}',
			'',
		].join('\n'),
	},
	{
		bug: 'refAccessChangeReset',
		name: 'a ref that reaches a loop variable on the fourth iteration, with a function expression in the loop',
		filename: 'ref-loop-function.js',
		code: [
			'function Component(props) {',
			'  const ref = useRef(null);',
			'  let a = null;',
			'  let b = null;',
			'  let c = null;',
			'  let d = null;',
			'  for (let i = 0; i < props.n; i++) {',
			'    consume(a);',
			'    a = [b][0];',
			'    b = [c][0];',
			'    c = [d][0];',
			'    d = [ref][0];',
			'    const f = () => {};',
			'    consume(f);',
			'  }',
			'  return <div />;',
			'}',
			'',
		].join('\n'),
	},
	{
		bug: 'refAccessChangeReset',
		name: 'a ref that reaches a loop variable on the fourth iteration, without a function expression',
		filename: 'ref-loop.js',
		code: [
			'function Component(props) {',
			'  const ref = useRef(null);',
			'  let a = null;',
			'  let b = null;',
			'  let c = null;',
			'  let d = null;',
			'  for (let i = 0; i < props.n; i++) {',
			'    consume(a);',
			'    a = [b][0];',
			'    b = [c][0];',
			'    c = [d][0];',
			'    d = [ref][0];',
			'  }',
			'  return <div />;',
			'}',
			'',
		].join('\n'),
		same: true,
	},
	{
		bug: 'edgeOrder',
		name: 'a mutation in a loop reaches a function through the phi of a variable read after the mutation',
		filename: 'loop-phi.js',
		code: [
			'let cache = null;',
			'function Component(props) {',
			'  const callbacks = [];',
			'  let x = [];',
			'  for (const item of props.items) {',
			'    const w = x;',
			'    const g = () => {',
			'      cache = w;',
			'      return w;',
			'    };',
			'    callbacks.push(g);',
			'    const y = [];',
			'    x = y;',
			'    y.push(item);',
			'    const z = [x];',
			'    callbacks.push(z);',
			'  }',
			'  return <div>{callbacks.length}</div>;',
			'}',
			'',
		].join('\n'),
	},
	{
		bug: 'edgeOrder',
		name: 'without a read after the mutation upstream reaches the function through the phi',
		filename: 'loop-phi-without-read.js',
		code: [
			'let cache = null;',
			'function Component(props) {',
			'  const callbacks = [];',
			'  let x = [];',
			'  for (const item of props.items) {',
			'    const w = x;',
			'    const g = () => {',
			'      cache = w;',
			'      return w;',
			'    };',
			'    callbacks.push(g);',
			'    const y = [];',
			'    x = y;',
			'    y.push(item);',
			'  }',
			'  return <div>{callbacks.length}</div>;',
			'}',
			'',
		].join('\n'),
		same: true,
	},
	{
		bug: 'outlineJsxRewriteIndex',
		name: 'outlined JSX in a later block of a callback replaces the instruction whose id is that of the JSX',
		filename: 'outline-jsx-later-block.js',
		options: [{environment: {enableJsxOutlining: true}}],
		code: [
			'function Component({arr, cond}) {',
			'  if (cond) {',
			'    useFoo();',
			'  }',
			'  return arr.map(i => {',
			'    if (i.x) {',
			'      foo();',
			'    }',
			'    const el = <Bar><Baz x={i.y} /></Bar>;',
			'    const a = i.a;',
			'    const b = i.b;',
			'    const c = i.c;',
			'    const d = i.d;',
			'    const e = i.e;',
			'    const f = i.f;',
			'    return [el, a, b, c, d, e, f];',
			'  });',
			'}',
			'',
		].join('\n'),
	},
	{
		bug: 'objectMethodComputed',
		name: 'an object method with a computed member key in a component with a conditional hook call',
		filename: 'object-method-computed-key.js',
		code: [
			'function Component(props) {',
			'  if (props.cond) {',
			'    useFoo();',
			'  }',
			'  const handlers = {',
			'    [props.key]() {',
			'      return props.value;',
			'    },',
			'  };',
			'  return <div handlers={handlers} />;',
			'}',
			'',
		].join('\n'),
	},
	{
		bug: 'objectMethodComputed',
		name: 'an object method with a computed identifier key gives no diagnostic either way',
		filename: 'object-method-computed-identifier.js',
		code: [
			'function Component(props) {',
			'  const key = props.key;',
			'  const handlers = {',
			'    [key]() {',
			'      return props.value;',
			'    },',
			'  };',
			'  return <div handlers={handlers} />;',
			'}',
			'',
		].join('\n'),
		same: true,
	},
	{
		bug: 'validateSourceLocationsGenerated',
		name: 'validateSourceLocations on a generated identifier whose location is GeneratedSource',
		filename: 'validate-source-locations-generated.js',
		options: [{environment: {validateSourceLocations: true}}],
		code: [
			'function Component({other, ...props}, ref) {',
			'  [props, ref] = useIdentity([props, ref]);',
			'  return <Stringify props={props} />;',
			'}',
			'',
		].join('\n'),
	},
];

const packages = rec.installed(nodeModules);
const {Linter} = packages.eslintApi;

function describeFix(fix) {
	return fix ? {range: fix.range, text: fix.text} : null;
}

function lint(plugin, code, filename, options) {
	const rules = {};
	for (const name of Object.keys(plugin.rules)) {
		if (name !== 'rules-of-hooks' && name !== 'exhaustive-deps') {
			// component-hook-factories has an empty schema and takes no
			// options.
			rules['react-hooks/' + name] = options.length > 0 && name !== 'component-hook-factories' ? ['error', ...options] : 'error';
		}
	}
	const config = {
		files: ['**/*', '**/*.*'],
		plugins: {'react-hooks': plugin},
		rules,
		languageOptions: rec.eslintLanguageOptions(packages, filename).languageOptions,
		linterOptions: {reportUnusedDisableDirectives: 'off'},
	};
	const messages = new Linter({cwd: rec.ROOT}).verify(code, config, filename);
	return messages.map((m) => ({
		ruleId: m.ruleId,
		fatal: Boolean(m.fatal),
		message: m.message,
		line: m.line,
		column: m.column,
		endLine: m.endLine ?? null,
		endColumn: m.endColumn ?? null,
		fix: describeFix(m.fix),
		suggestions: (m.suggestions || []).map((s) => ({desc: s.desc, fix: describeFix(s.fix)})),
	}));
}

const pluginOf = (module) => (module.rules ? module : module.default);
const upstreamPlugin = pluginOf(rec.loadPlugin(nodeModules, []));
const differences = [];
for (const c of CASES) {
	const filename = rec.ROOT + '/' + c.filename;
	const options = c.options || [];
	const upstream = lint(upstreamPlugin, c.code, filename, options);
	const messages = lint(pluginOf(rec.loadPlugin(nodeModules, [c.bug])), c.code, filename, options);
	if (upstream.some((m) => m.fatal)) {
		throw new Error(`${c.name}: ESLint cannot parse the case: ${upstream[0].message}`);
	}
	const same = JSON.stringify(upstream) === JSON.stringify(messages);
	if (same !== Boolean(c.same)) {
		throw new Error(`${c.name}: the messages with and without the bug are ${same ? 'equal' : 'different'}`);
	}
	if (same) {
		// A case that checks the bug's removal changes nothing else.
		continue;
	}
	differences.push({
		bug: c.bug,
		name: c.name,
		difference: DIFFERENCES[c.bug],
		filename,
		code: c.code,
		options,
		upstream,
		messages,
	});
}

// The LRUCache operations: fill a cache of 4 slots, then get entries at
// different distances from the head, with and without the head at slot 0.
const OPERATIONS = [
	['push', 'a'], ['push', 'b'], ['push', 'c'], ['push', 'd'],
	['get', 'b'], ['get', 'd'], ['push', 'e'], ['get', 'c'], ['get', 'x'], ['push', 'f'], ['get', 'e'],
];

// runCache applies OPERATIONS to a new cache of 4 slots and returns, after
// each, the result of a get (null for a miss or a push), the head index and
// the key of each slot (null for an empty slot).
function runCache(rc) {
	const cache = new rc.LRUCache(4);
	return OPERATIONS.map(([op, key]) => {
		let result = null;
		if (op === 'push') {
			cache.push(key, key.toUpperCase());
		} else {
			result = cache.get(key);
		}
		const slots = rc.lruValues(cache).map((entry) => (Array.isArray(entry) ? entry[0] : null));
		return {op, key, result, head: rc.lruHead(cache), slots};
	});
}

const upstreamCache = runCache(loadInternals(nodeModules, []));
const portCache = runCache(loadInternals(nodeModules, ['LRUCache']));
differences.push({
	bug: 'LRUCache',
	name: 'LRUCache.get moves the found entry to the head and keeps the order of the others',
	difference: DIFFERENCES.LRUCache,
	size: 4,
	upstreamCache,
	portCache,
});

fs.writeFileSync(outputFile, JSON.stringify(differences, null, '\t') + '\n');
console.log(`${differences.length} differences written to ${path.resolve(outputFile)}`);
