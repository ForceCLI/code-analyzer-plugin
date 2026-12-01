// Cases written for the Go port of prefer-to-have-been-called,
// prefer-to-have-been-called-times, prefer-expect-resolves,
// require-to-throw-message, no-restricted-matchers and
// no-large-snapshots, for branches the plugin's tests do not cover:
// calls without the argument that the first three rules read (upstream
// throws), computed accessors and modifiers in the fixes, empty messages
// of no-restricted-matchers, and the allowedSnapshots values and snapshot
// statements of no-large-snapshots. generate/extract-jest-rule-cases.js
// records what the installed plugin reports for them in testdata/extra;
// each export of this module is the cases of one rule.
'use strict';

const lines = (n) => '`' + '\nline'.repeat(n) + '\n`';

module.exports = {
	'prefer-to-have-been-called': {
		valid: [
			'expect(a).toBeCalledTimes(0n); expect(a).toBeCalledTimes(...[0]); expect(a).toBeCalledTimes(-0); expect(a).toHaveBeenCalledTimes("0");',
		],
		invalid: [
			'expect(a).toHaveBeenCalledTimes();',
			'expect(a).resolves.not.toBeCalledTimes(0); expect(a)[\'not\'][\'toHaveBeenCalledTimes\'](0, b,); expect(a).toHaveBeenCalledTimes(0.0, /* c */ 1);',
		],
	},
	'prefer-to-have-been-called-times': {
		valid: [
			'expect(a.calls).toHaveLength(1); expect(a.mock).toHaveLength(1); expect(mock.calls).toHaveLength(1); expect(a.mock.calls).toBe(1);',
		],
		invalid: [
			'expect().toHaveLength(1);',
			'expect(a[\'mock\'][\'calls\']).toHaveLength(1); expect(a.mock.calls).not.toHaveLength(0); expect(a.mock.calls).resolves[\'toHaveLength\'](2);',
		],
	},
	'prefer-expect-resolves': {
		valid: ['expect(a, await b).toBe(1); expect.soft(await a).toBe(1);'],
		invalid: [
			'async () => { expect().toBe(1); }',
			'async () => { expect(await /* c */ a, b).not.toBe(1); expect(await (a)).resolves.toBe(1); }',
		],
	},
	'require-to-throw-message': {
		valid: ['expect(a).rejects.not.toThrow(); expect(a).toThrow(...b); expect(a).toThrowErrorMatchingSnapshot();'],
		invalid: ['expect(a)[\'toThrowError\'](); expect(a).rejects.toThrow(); expect(a).resolves.toThrowError();'],
	},
	'no-restricted-matchers': {
		valid: [
			{code: 'expect(a).toBe(1); expect(a).resolves.toEqual(1);', options: [{'not': null, 'toBe.not': 'x'}]},
		],
		invalid: [
			{code: 'expect(a).toBe(1); expect(a).not.toBe(1); expect(a)[\'resolves\'][\'not\'].toBe(1);', options: [{'toBe': '', 'not': 'no not', 'resolves.not': null}]},
			{code: 'expect(a).rejects.toBe(1);', options: [{'rejects': 'Use {{ restriction }} less', '1': null}]},
		],
	},
	'no-large-snapshots': {
		valid: [
			{code: 'exports.a + ' + lines(60) + ';', filename: '/a.jsx.snap', options: [{allowedSnapshots: {'/a.jsx.snap': ['a']}}]},
			{code: 'exports[`a`] = ' + lines(60) + ';', filename: '/a.jsx.snap', options: [{allowedSnapshots: {'/b.snap': [1], '/a.jsx.snap': ['b', 'a']}}]},
			{code: 'expect(a).toMatchInlineSnapshot(' + lines(3) + ');', filename: 'a.js', options: [{inlineMaxSize: 4, maxSize: 1}]},
		],
		invalid: [
			{code: 'exports[`a`] = ' + lines(3) + ';', filename: '/a.jsx.snap', options: [{allowedSnapshots: {'a.jsx.snap': ['a']}}]},
			{code: 'expect(a).toMatchInlineSnapshot(' + lines(3) + ');', filename: 'a.js', options: [{allowedSnapshots: {'/a.js': ['a'], 'b': []}}]},
			{code: 'exports[`a`] = ' + lines(3) + ';', filename: '/a.jsx.snap', options: [{allowedSnapshots: {'/a.jsx.snap': [1]}}]},
			{code: 'exports[`a`] = ' + lines(3) + ';', filename: '/a.jsx.snap', options: [{allowedSnapshots: {'/a.jsx.snap': [null]}}]},
			{code: 'exports.a = ' + lines(3) + ';\nexports.b || ' + lines(2) + ';\nfoo(' + lines(4) + ');', filename: '/a.jsx.snap', options: [{maxSize: 1.5, allowedSnapshots: {'/a.jsx.snap': ['b']}}]},
			{code: 'expect(a).toMatchInlineSnapshot(' + lines(1) + '); expect(a).toThrowErrorMatchingInlineSnapshot(`x`, ' + lines(3) + ');', filename: 'a.js', options: [{inlineMaxSize: 0}]},
		],
	},
};
