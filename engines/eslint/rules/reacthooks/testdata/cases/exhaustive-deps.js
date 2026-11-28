// Cases written for this port: code on which eslint-plugin-react-hooks
// 7.1.1's exhaustive-deps throws (see testdata/differences.json).
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

new RuleTester({languageOptions: {parser: require('@typescript-eslint/parser')}}).run('exhaustive-deps', plugin.default.rules['exhaustive-deps'], {
	valid: [],
	invalid: [
		// A non-null assertion in an optional chain in the dependency array.
		{code: 'function C({a}) { useEffect(() => { a?.b; }, [a?.b!]); }', errors: 1},
		{code: 'function C({a}) { useMemo(() => a?.b!.c, [a?.b!.c]); }', errors: 1},
	],
});

new RuleTester().run('exhaustive-deps', plugin.default.rules['exhaustive-deps'], {
	valid: [
		'class X { #b; m(a) { useEffect(() => { a.#b; }, [a]); } }',
	],
	invalid: [
		// A private member of a dependency.
		{code: 'class X { #b; m(a) { useEffect(() => { a.#b; }, []); } }', errors: 1},
		{code: 'class X { #b; m(a) { useEffect(() => { a.c.#b; }, []); } }', errors: 1},
	],
});
