// Cases of jsx-curly-spacing with an element or fragment in braces as an
// attribute value (foo={<a />}), whose JSXExpressionContainer the rule
// reads.
'use strict';

const {RuleTester} = require('eslint');
const rule = require('eslint-plugin-react').rules['jsx-curly-spacing'];

const codes = [
	'<App foo={ <a /> } />',
	'<App foo= {<a />} />',
	'<App foo = { <></> } bar={<b />} />',
	'<App foo={\n  <a />\n} />',
	'<App foo={\n  <a />} bar={<b />\n} />',
	'<App foo={(<a />)} bar={ (<b />) } />',
];

new RuleTester().run('jsx-curly-spacing', rule, {
	valid: [],
	invalid: [
		...codes.map((code) => ({code, errors: 1})),
		...codes.map((code) => ({code, options: [{when: 'always', allowMultiline: false}], errors: 1})),
	],
});
