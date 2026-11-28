// Cases written for this port; see enforce-bem-usage.js. These are CSS
// cases of rules that report a part of a declaration value.
module.exports = [
	{
		rule: 'lwc-token-to-slds-hook',
		language: 'css',
		valid: [],
		invalid: [
			{name: 'bug: a token on a later line of the value', code: '.a {\n  margin: 1px\n    var(--lwc-spacingSmall);\n}', filename: 'test.css'},
		],
	},
	{
		rule: 'no-slds-namespace-for-custom-hooks',
		language: 'css',
		valid: [],
		invalid: [
			{name: 'bug: a hook on a later line of the value', code: '.a {\n  border: 1px solid\n    var(--slds-my-custom-color);\n}', filename: 'test.css'},
		],
	},
	{
		rule: 'no-hardcoded-values-slds2',
		language: 'css',
		valid: [],
		invalid: [
			{name: 'bug: a value that ends at the end of its line', code: '.a {\n  padding: 16px\n}', filename: 'test.css'},
			{name: 'bug: a value on a later line of the value', code: '.a {\n  margin: 0\n    16px;\n}', filename: 'test.css'},
			{name: 'a value with a semicolon', code: '.a {\n  padding: 16px;\n}', filename: 'test.css'},
		],
	},
];
