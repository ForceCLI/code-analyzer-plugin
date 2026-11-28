// Cases of jsx-wrap-multilines for which upstream throws: "parens-new-line"
// with multiline JSX that starts in column 1 of a line after the token
// before it.
'use strict';

const {RuleTester} = require('eslint');
const rule = require('eslint-plugin-react').rules['jsx-wrap-multilines'];

new RuleTester().run('jsx-wrap-multilines', rule, {
	valid: [],
	invalid: [
		{code: 'x =\n <div>\n </div>;', options: [{assignment: 'parens-new-line'}]},
		{code: 'const x =\n <div>\n </div>;', options: [{declaration: 'parens-new-line'}]},
	],
});
