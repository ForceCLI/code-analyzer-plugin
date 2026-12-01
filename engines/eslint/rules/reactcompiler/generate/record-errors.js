#!/usr/bin/env node
// Records the React Compiler's error details and their printed messages
// from the installed eslint-plugin-react-hooks bundle, as the expected
// values of the Go tests of compiler_error.go:
//
//   - every CompileError event that the plugin's compiler run
//     (runReactCompilerImpl with the plugin's default options) logs for each
//     fixture input, with the detail's fields, severity, primary location,
//     toString() and printErrorMessage() with and without {eslint: true};
//   - for each fixture with events, a CompilerError holding all its details,
//     printed the same ways;
//   - details built here to reach the cases the fixtures do not (every
//     category's heading, hints, null and generated locations, long
//     locations, filenames, suggestions);
//   - every call of @babel/code-frame's codeFrameColumns made while printing,
//     with its output or the error it throws, so that the Go tests can check the printing without
//     the Babel layer.
//
// Usage:
//   node record-errors.js <node_modules folder> <fixtures folder> <output file>
//
// <node_modules folder> is code analyzer's node_modules folder. <fixtures
// folder> is compiler/packages/babel-plugin-react-compiler/src/__tests__/fixtures/compiler
// of facebook/react at 1ddff43c41147b880c22eb363e07aade5a71c5d9. The
// filename given to the compiler is /project/<path of the fixture>, which
// appears in the messages of .ts and .tsx files.

'use strict';

const fs = require('node:fs');
const path = require('node:path');

const [nodeModules, fixturesFolder, outputFile] = process.argv.slice(2);
if (!nodeModules || !fixturesFolder || !outputFile) {
	console.error('usage: node record-errors.js <node_modules folder> <fixtures folder> <output file>');
	process.exit(2);
}

const rc = require('./bundle-internals.js')(nodeModules);

const sources = {};
const frames = [];
const frameKeys = new Set();
let currentSource = null;
const codeFrameColumns = rc.libExports.codeFrameColumns;
rc.libExports.codeFrameColumns = function (rawLines, loc, opts) {
	let output = null;
	let error = null;
	try {
		output = codeFrameColumns(rawLines, loc, opts);
	} catch (e) {
		error = String(e);
	}
	const key = JSON.stringify([currentSource, loc.start, loc.end, opts.message, opts.linesAbove, opts.linesBelow]);
	if (!frameKeys.has(key)) {
		frameKeys.add(key);
		const frame = {
			source: currentSource,
			start: {line: loc.start.line, column: loc.start.column},
			end: {line: loc.end.line, column: loc.end.column},
			message: opts.message,
			linesAbove: opts.linesAbove,
			linesBelow: opts.linesBelow,
		};
		if (error != null) {
			frame.error = error;
		} else {
			frame.output = output;
		}
		frames.push(frame);
	}
	if (error != null) {
		throw new Error(error);
	}
	return output;
};

function serializeLoc(loc) {
	if (loc == null) {
		return null;
	}
	if (typeof loc === 'symbol') {
		return 'generated';
	}
	const pos = p => {
		const out = {line: p.line, column: p.column};
		if (typeof p.index === 'number') {
			out.index = p.index;
		}
		return out;
	};
	const out = {start: pos(loc.start), end: pos(loc.end)};
	if (loc.filename != null) {
		out.filename = loc.filename;
	}
	return out;
}

function serializeSuggestions(suggestions) {
	if (!Array.isArray(suggestions)) {
		return null;
	}
	return suggestions.map(s => {
		const out = {op: s.op, range: s.range, description: s.description};
		if ('text' in s) {
			out.text = s.text;
		}
		return out;
	});
}

function serializeDetail(detail) {
	if (detail instanceof rc.CompilerDiagnostic) {
		return {
			class: 'CompilerDiagnostic',
			category: detail.category,
			reason: detail.reason,
			description: detail.description ?? null,
			details: detail.options.details.map(d =>
				d.kind === 'error'
					? {kind: 'error', loc: serializeLoc(d.loc), message: d.message ?? null}
					: {kind: 'hint', message: d.message},
			),
			suggestions: serializeSuggestions(detail.suggestions),
		};
	}
	return {
		class: 'CompilerErrorDetail',
		category: detail.category,
		reason: detail.reason,
		description: detail.description ?? null,
		loc: serializeLoc(detail.loc),
		suggestions: serializeSuggestions(detail.suggestions),
	};
}

const recorded = [];

function record(sourceId, detail) {
	recorded.push(detail);
	currentSource = sourceId;
	const source = sources[sourceId];
	const out = {
		source: sourceId,
		detail: serializeDetail(detail),
		severity: detail.severity,
		primaryLocation: serializeLoc(detail.primaryLocation()),
		string: detail.toString(),
		eslintMessage: detail.printErrorMessage(source, {eslint: true}),
	};
	const message = detail.printErrorMessage(source, {eslint: false});
	if (message !== out.eslintMessage) {
		out.message = message;
	}
	return out;
}

function recordAggregate(sourceId, details) {
	currentSource = sourceId;
	const source = sources[sourceId];
	const error = new rc.CompilerError();
	for (const detail of details) {
		if (detail instanceof rc.CompilerDiagnostic) {
			error.pushDiagnostic(detail);
		} else {
			error.pushErrorDetail(detail);
		}
	}
	const out = {
		source: sourceId,
		details: details.map(d => {
			const i = recorded.indexOf(d);
			if (i < 0) {
				throw new Error('aggregate of a detail that was not recorded');
			}
			return i;
		}),
		disabled: error.disabledDetails.length,
		string: error.toString(),
		fullMessage: error.printErrorMessage(source, {eslint: false}),
		hasErrors: error.hasErrors(),
		hasWarning: error.hasWarning(),
		hasHints: error.hasHints(),
	};
	if (error.message !== out.string) {
		throw new Error('CompilerError.message differs from toString()');
	}
	const eslintMessage = error.printErrorMessage(source, {eslint: true});
	if (eslintMessage !== out.fullMessage) {
		out.eslintMessage = eslintMessage;
	}
	return out;
}

const details = [];
const aggregates = [];

const files = fs.readdirSync(fixturesFolder, {recursive: true})
	.filter(f => /\.(js|jsx|mjs|ts|tsx)$/.test(f))
	.sort();
for (const f of files) {
	const text = fs.readFileSync(path.join(fixturesFolder, f), 'utf8');
	const filename = '/project/' + f.split(path.sep).join('/');
	const result = rc.runReactCompilerImpl({
		sourceCode: {text, getAllComments: () => []},
		filename,
		userOpts: {},
	});
	const events = result.events.filter(e => e.kind === 'CompileError');
	if (events.length === 0) {
		continue;
	}
	sources[filename] = text;
	for (const event of events) {
		details.push(record(filename, event.detail));
	}
	if (events.length > 1) {
		aggregates.push(recordAggregate(filename, events.map(e => e.detail)));
	}
}

// Details built here.
const synthetic = [
	'function Component(props) {',
	'  const x = [];',
	'  x.push(props.value);',
	'\tif (props.cond) {',
	'    return <div>{x}</div>;',
	'  }',
	'  const y = {',
	'    a: 1,',
	'    b: 2,',
	'    c: 3,',
	'    d: 4,',
	'    e: 5,',
	'    f: 6,',
	'  };',
	'  return y;',
	'}',
	'',
].join('\n');
sources['synthetic'] = synthetic;
sources['synthetic-crlf'] = synthetic.replace(/\n/g, '\r\n');
const loc = (sl, sc, el, ec, filename) => {
	const out = {start: {line: sl, column: sc}, end: {line: el, column: ec}};
	if (filename != null) {
		out.filename = filename;
	}
	return out;
};
const built = [];
for (const category of Object.keys(rc.ErrorCategory)) {
	built.push(['synthetic', new rc.CompilerErrorDetail({
		category,
		reason: 'Reason for ' + category,
		description: 'Description for ' + category,
		loc: loc(3, 2, 3, 21),
		suggestions: null,
	})]);
	built.push(['synthetic', rc.CompilerDiagnostic.create({
		category,
		reason: 'Diagnostic for ' + category,
		description: null,
	}).withDetails({kind: 'error', loc: loc(2, 8, 2, 10), message: 'here'})]);
}
const diagnostic = (extra, ...ds) => rc.CompilerDiagnostic.create({
	category: rc.ErrorCategory.Immutability,
	reason: 'This value cannot be modified',
	description: 'Modifying a value used previously in JSX is not allowed',
	...extra,
}).withDetails(...ds);
built.push(['synthetic', diagnostic({},
	{kind: 'error', loc: loc(3, 2, 3, 3), message: 'value cannot be modified'},
	{kind: 'hint', message: 'Consider copying the value'},
	{kind: 'error', loc: loc(5, 4, 5, 26), message: null},
	{kind: 'error', loc: null, message: 'no location'},
	{kind: 'error', loc: rc.GeneratedSource, message: 'generated'})]);
built.push(['synthetic', diagnostic({description: null},
	{kind: 'hint', message: 'Only a hint'})]);
built.push(['synthetic', diagnostic({description: ''},
	{kind: 'error', loc: loc(7, 8, 16, 1), message: 'long'})]);
built.push(['synthetic', diagnostic({},
	{kind: 'error', loc: loc(1, 0, 11, 2), message: 'ten lines'})]);
built.push(['synthetic', diagnostic({},
	{kind: 'error', loc: loc(1, 0, 10, 2), message: 'nine lines'})]);
built.push(['synthetic', diagnostic({},
	{kind: 'error', loc: loc(4, 1, 4, 5, '/project/a.tsx'), message: 'tab'})]);
built.push(['synthetic-crlf', diagnostic({},
	{kind: 'error', loc: loc(7, 8, 16, 1, '/project/b.ts'), message: 'crlf'})]);
built.push(['synthetic', diagnostic({},
	{kind: 'error', loc: loc(40, 0, 41, 1), message: 'past the end'})]);
built.push(['synthetic', diagnostic({suggestions: [
	{op: rc.CompilerSuggestionOperation.InsertBefore, range: [10, 12], description: 'Insert', text: 'a'},
	{op: rc.CompilerSuggestionOperation.InsertAfter, range: [10, 12], description: 'Append', text: 'b'},
	{op: rc.CompilerSuggestionOperation.Replace, range: [3, 5], description: 'Replace', text: 'c'},
	{op: rc.CompilerSuggestionOperation.Remove, range: [0, 1], description: 'Remove'},
]}, {kind: 'error', loc: loc(2, 2, 2, 7), message: 'with suggestions'})]);
built.push(['synthetic', diagnostic({}, {kind: 'error', loc: loc(2, 2, 2, 7), message: ''})]);
for (const [description, l] of [
	[undefined, loc(2, 2, 2, 7)],
	[null, null],
	['', rc.GeneratedSource],
	['Has a description', loc(5, 0, 15, 1, '/project/c.ts')],
	['Long', loc(1, 0, 16, 0)],
]) {
	built.push(['synthetic', new rc.CompilerErrorDetail({
		category: rc.ErrorCategory.Todo,
		reason: '(BuildHIR::lowerStatement) Handle TryStatement',
		description,
		loc: l,
	})]);
}
for (const [sourceId, detail] of built) {
	details.push(record(sourceId, detail));
}
aggregates.push(recordAggregate('synthetic', built.slice(0, 6).map(b => b[1])));
aggregates.push(recordAggregate('synthetic', [built[built.length - 1][1]]));
aggregates.push(recordAggregate('synthetic', []));
aggregates.push(recordAggregate('synthetic', built.filter(b => b[1].category === 'Todo').map(b => b[1])));
aggregates.push(recordAggregate('synthetic', built.filter(b => b[1].category === 'UnsupportedSyntax').map(b => b[1])));

const rules = rc.LintRules.map(r => ({
	category: r.category,
	severity: r.severity,
	name: r.name,
	description: r.description,
	preset: r.preset,
}));

// One entry per line keeps the file small and its diffs readable.
const lines = list => '[\n' + list.map(x => JSON.stringify(x)).join(',\n') + '\n]';
const sourceLines = '{\n' + Object.entries(sources).map(([k, v]) => JSON.stringify(k) + ': ' + JSON.stringify(v)).join(',\n') + '\n}';
fs.writeFileSync(outputFile, '{\n"rules": ' + lines(rules) + ',\n"sources": ' + sourceLines + ',\n"frames": ' + lines(frames) +
	',\n"details": ' + lines(details) + ',\n"aggregates": ' + lines(aggregates) + '\n}\n');
console.error(`${Object.keys(sources).length} sources, ${details.length} details, ${aggregates.length} aggregates, ${frames.length} code frames`);
