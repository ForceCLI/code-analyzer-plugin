// Cases of jsx-first-prop-new-line for which upstream throws: the
// "multiprop" option on a multiline opening element without attributes.
'use strict';

const {RuleTester} = require('eslint');
const rule = require('eslint-plugin-react').rules['jsx-first-prop-new-line'];

new RuleTester().run('jsx-first-prop-new-line', rule, {
	valid: [
		{code: '<Foo\n/>', options: ['multiprop']},
		{code: '<div\n></div>', options: ['multiprop']},
	],
	invalid: [],
});
