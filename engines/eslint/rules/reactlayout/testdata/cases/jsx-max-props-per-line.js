// Cases of jsx-max-props-per-line for which upstream throws: a maximum
// with a fraction, which the schema allows.
'use strict';

const {RuleTester} = require('eslint');
const rule = require('eslint-plugin-react').rules['jsx-max-props-per-line'];

new RuleTester().run('jsx-max-props-per-line', rule, {
	valid: [],
	invalid: [
		{code: '<App foo bar baz />', options: [{maximum: 1.5}]},
		{code: '<App\n  foo bar baz\n  qux\n/>', options: [{maximum: 2.5}]},
	],
});
