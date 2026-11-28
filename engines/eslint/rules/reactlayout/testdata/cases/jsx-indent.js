// Cases of jsx-indent for which upstream throws: an element after the :
// of a conditional expression whose preceding tokens are all punctuators
// other than /.
'use strict';

const {RuleTester} = require('eslint');
const rule = require('eslint-plugin-react').rules['jsx-indent'];

new RuleTester().run('jsx-indent', rule, {
	valid: [
		{code: '[] ? [] : <a />;'},
		{code: '[] ? [] :\n<a />;'},
	],
	invalid: [],
});
