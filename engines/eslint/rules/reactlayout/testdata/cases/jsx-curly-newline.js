// Cases of jsx-curly-newline with an element or fragment in braces as an
// attribute value (foo={<a />}), whose JSXExpressionContainer the rule
// reads.
'use strict';

const {RuleTester} = require('eslint');
const rule = require('eslint-plugin-react').rules['jsx-curly-newline'];

const codes = [
	'<App foo={ <a /> } />',
	'<App foo= {<a />} />',
	'<App foo = { <></> } bar={<b />} />',
	'<App foo={\n  <a />\n} />',
	'<App foo={\n  <a />} bar={<b />\n} />',
	'<App foo={(<a />)} bar={ (<b />) } />',
];

new RuleTester().run('jsx-curly-newline', rule, {
	valid: [],
	invalid: [
		...codes.map((code) => ({code, errors: 1})),
		...codes.map((code) => ({code, options: ['consistent'], errors: 1})),
	],
});
