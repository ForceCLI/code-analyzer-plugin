// Cases written for the Go port of eslint-plugin-jest's prefer-comparison-matcher,
// prefer-equality-matcher, prefer-to-be, prefer-to-contain,
// prefer-to-have-length, prefer-strict-equal and prefer-called-with, for
// branches the plugin's tests do not cover: expect calls without
// arguments, computed and optional member accesses in the fixed code,
// modifiers written as string properties, and matchers that are not
// called through a member. generate/extract-jest-rule-cases.js records
// what the installed plugin reports for them in testdata/extra; each
// export of this module is the cases of one rule.
'use strict';

module.exports = {
	'prefer-comparison-matcher': {
		valid: [
			'expect(a > `b`).toBe(true);',
			'expect(a in b).toBe(true);',
			'expect(a > b).toBe(...c);',
		],
		invalid: [
			'expect().toBe(true);',
			"expect(a > b)['toBe'](false);",
			'expect(a >= b).resolves.not.toEqual(true);',
			'expect(a < b).rejects.toStrictEqual(false);',
			'expect(a <= b).toBe(true as boolean);',
		],
	},
	'prefer-equality-matcher': {
		valid: [
			'expect(a == b).toBe(true);',
			'expect(a === b).toBe(1);',
		],
		invalid: [
			'expect().toBe(true);',
			"expect(a !== b)['not'].toEqual(false);",
			'expect(a === b).resolves.toStrictEqual(true);',
		],
	},
	'prefer-to-be': {
		valid: [
			'expect(a).toEqual(/a/u);',
			'expect(a).toEqual(...b);',
			'expect(a).toBe(1);',
			'expect(a).toEqual(-b);',
		],
		invalid: [
			"expect(a)['not'].toBeUndefined();",
			"expect(a)['not']['toBeDefined']();",
			'expect(a). not.toBeUndefined();',
			'expect(a)\n\t.not\n\t.toBeUndefined();',
			'expect(a).toEqual(1n);',
			'expect(a).toEqual(-1n);',
			'expect(a).toStrictEqual(`a${b}`);',
			'expect(a).resolves.not.toEqual(undefined);',
			'expect(a).toEqual(null, b,);',
			"expect(a)['toEqual'](NaN);",
			'expect(a).toEqual(undefined /* c */);',
		],
	},
	'prefer-to-contain': {
		valid: [
			'expect(a.includes(...b)).toBe(true);',
			'expect(a.includes(b, c)).toBe(true);',
			'expect().toBe(true);',
		],
		invalid: [
			"expect(a['includes'](b)).toBe(true);",
			'expect(a?.includes(b)).toBe(true);',
			'expect(a.includes(b)).resolves.not.toEqual(false);',
			'expect(a . includes(b)).toBe(false);',
			"expect((a)[('includes')](b)).toBe(true);",
			'expect((a).includes(b)).toBe(true);',
		],
	},
	'prefer-to-have-length': {
		valid: [
			'expect(a.size).toBe(1);',
			'expect(a.length).toBeGreaterThan(1);',
		],
		invalid: [
			'expect().toBe(1);',
			"expect(a['length']).toBe(1);",
			'expect(a?.length).toBe(1);',
			'expect(a . length).toBe(1);',
			"expect(a[('length')]).toBe(1);",
			'expect((a).length).toBe(1);',
			'expect(a.length).resolves.not.toEqual(1);',
		],
	},
	'prefer-strict-equal': {
		valid: ['expect(a).toStrictEqual(b);'],
		invalid: ["expect(a)['toEqual'](b);", 'expect(a).not.toEqual(b);'],
	},
	'prefer-called-with': {
		valid: ["expect(a)['not'].toBeCalled();", 'expect(a).resolves.not.toHaveBeenCalled();'],
		invalid: ["expect(a)['toHaveBeenCalled']();", 'expect(a).resolves.toBeCalled();'],
	},
};
