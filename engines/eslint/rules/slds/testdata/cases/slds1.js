// Cases written for this port; see enforce-bem-usage.js. These are cases
// of the deprecated no-deprecated-slds-classes rule and of the SLDS 1 rules,
// which code analyzer's SLDS configuration elements do not turn on.
const css = 'test.css';
const sldsRules = (rules) => ({sldsRules: rules});
module.exports = [
	{
		rule: 'no-deprecated-slds-classes',
		language: 'css',
		valid: [
			{name: 'no-deprecated-classes-slds2 as error in a list', code: '.slds-has-icon_left-right { border: 0; }', filename: css, settings: sldsRules({'@salesforce-ux/slds/no-deprecated-classes-slds2': ['error']})},
			{name: 'no-deprecated-classes-slds2 as 2', code: '.slds-has-icon_left-right { border: 0; }', filename: css, settings: sldsRules({'@salesforce-ux/slds/no-deprecated-classes-slds2': 2})},
			{name: 'no-deprecated-classes-slds2 as true', code: '.slds-has-icon_left-right { border: 0; }', filename: css, settings: sldsRules({'@salesforce-ux/slds/no-deprecated-classes-slds2': true})},
			{name: 'no-deprecated-classes-slds2 with an empty list', code: '.slds-has-icon_left-right { border: 0; }', filename: css, settings: sldsRules({'@salesforce-ux/slds/no-deprecated-classes-slds2': []})},
		],
		invalid: [
			{name: 'no-deprecated-classes-slds2 off', code: '.slds-has-icon_left-right { border: 0; }', filename: css, settings: sldsRules({'@salesforce-ux/slds/no-deprecated-classes-slds2': 'off'})},
			{name: 'no-deprecated-classes-slds2 as 0', code: '.slds-has-icon_left-right { border: 0; }', filename: css, settings: sldsRules({'@salesforce-ux/slds/no-deprecated-classes-slds2': 0})},
			{name: 'no-deprecated-classes-slds2 as false', code: '.slds-has-icon_left-right { border: 0; }', filename: css, settings: sldsRules({'@salesforce-ux/slds/no-deprecated-classes-slds2': false})},
			{name: 'no-deprecated-classes-slds2 off in a list', code: '.slds-has-icon_left-right { border: 0; }', filename: css, settings: sldsRules({'@salesforce-ux/slds/no-deprecated-classes-slds2': ['off']})},
			{name: 'sldsRules that is not an object', code: '.slds-has-icon_left-right { border: 0; }', filename: css, settings: sldsRules('@salesforce-ux/slds/no-deprecated-classes-slds2')},
			{name: 'other rules in sldsRules', code: '.slds-has-icon_left-right { border: 0; }', filename: css, settings: sldsRules({'@salesforce-ux/slds/no-hardcoded-values-slds2': 'warn'})},
			{name: 'a file named .html', code: '.slds-has-icon_left-right { border: 0; }', filename: 'test.html'},
			{name: 'classes of a compound selector', code: '.a.slds-has-icon_left-right > .slds-has-icon_left-right:hover { border: 0; }', filename: css},
		],
	},
	{
		rule: 'no-deprecated-slds-classes',
		language: 'html',
		valid: [
			{name: 'an HTML file', code: '<div class="slds-has-icon_left-right"></div>'},
		],
		invalid: [],
	},
	{
		rule: 'no-deprecated-tokens-slds1',
		language: 'css',
		valid: [
			{name: 't with an upper case name', code: '.a { color: T(account); }', filename: css},
			{name: 'a token outside token()', code: '.a { color: account; }', filename: css},
			{name: 'error: the name of an Object.prototype function', code: '.a { color: token(constructor); }', filename: css},
			{name: 'error: toString in t()', code: '.a { color: t(toString); }', filename: css},
			{name: 'error: __proto__', code: '.a { color: token(__proto__); }', filename: css},
		],
		invalid: [
			{name: 't()', code: '.a { color: t(account); }', filename: css},
			{name: 'spaces in the call', code: '.a { color: token( account ); }', filename: css},
			{name: 'a token in a nested function', code: '.a { color: token(calc(account)); }', filename: css},
			{name: 'a t() call in a token() call', code: '.a { color: token(account, t(brandPrimary)); }', filename: css},
			{name: 'two tokens', code: '.a { color: token(account); background: t(brandPrimary); }', filename: css},
			{name: 'a hook with a plain value', code: '.a { padding: token(spacingXSmall); }', filename: css},
			{name: 'a hook whose value is a var() of another hook', code: '.a { color: token(brandContrast); }', filename: css},
			{name: 'text before the token in UTF-16', code: '/* é😀 */\n.a { color: token(account); }', filename: css},
			{name: 'a token at the start of a line', code: '.a {\n  color: token(\naccount);\n}', filename: css},
			{name: 'a token in a custom property', code: '.a { --x: token(account); }', filename: css},
		],
	},
	{
		rule: 'no-hardcoded-values-slds1',
		language: 'css',
		valid: [
			{name: 'no-hardcoded-values-slds2 turned on', code: '.a { color: #ff0000; padding: 16px; }', filename: css, settings: sldsRules({'@salesforce-ux/slds/no-hardcoded-values-slds2': 'warn'})},
		],
		invalid: [
			{name: 'no-hardcoded-values-slds2 off', code: '.a { color: #ff0000; padding: 16px; }', filename: css, settings: sldsRules({'@salesforce-ux/slds/no-hardcoded-values-slds2': 'off'})},
			{name: 'bug: a value that ends at the end of its line', code: '.a {\n  padding: 16px\n}', filename: css},
			{name: 'bug: a value on a later line of the value', code: '.a {\n  margin: 0\n    16px;\n}', filename: css},
			{name: 'colors, densities, fonts and a shadow', code: '.a { background-color: #fff; border-color: #dddbda; margin: 0.5rem 1rem; font-size: 0.75rem; font-weight: 700; line-height: 1.5; box-shadow: 0 2px 2px 0 rgba(0, 0, 0, 0.1); border-radius: 0.25rem; }', filename: css},
			{name: 'reportNumericValue hasReplacement', code: '.a { padding: 13px 16px; }', filename: css, options: [{reportNumericValue: 'hasReplacement'}]},
		],
	},
];
