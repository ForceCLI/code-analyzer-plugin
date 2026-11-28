// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['role-supports-aria-props'];

new RuleTester().run('role-supports-aria-props', rule, {
  valid: [
    { code: '<img src="true" aria-checked />' },
    { code: '<img src={1} aria-checked />' },
    { code: '<menu type="true" aria-checked />' },
    { code: '<img src="a.svg" aria-checked />' },
  ],
  invalid: [],
});
