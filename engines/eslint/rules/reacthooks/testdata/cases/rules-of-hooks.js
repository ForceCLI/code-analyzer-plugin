// Cases written for this port: code on which eslint-plugin-react-hooks
// 7.1.1's rules-of-hooks throws (see testdata/differences.json).
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

new RuleTester().run('rules-of-hooks', plugin.default.rules['rules-of-hooks'], {
	valid: [
		// A hook call in unreachable code at the top level, after a throw.
		'throw x; useFoo();',
		'function useA() { return; useFoo(); }\nthrow x;\nuseBar();',
	],
	invalid: [
		{code: 'useFoo();\nthrow x;\nuseBar();', errors: 1},
	],
});
