// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['no-redundant-roles'];

new RuleTester().run('no-redundant-roles', rule, {
  valid: [
    { code: '<menu type="true" role="toolbar" />' },
    { code: '<menu type={1} role="toolbar" />' },
    { code: '<menu type="toolbar" role="toolbar" />' },
    { code: '<img src="true" role="img" />' },
    { code: '<img src={1} role="img" />' },
    { code: '<img src={[".svg"]} role="img" />' },
    { code: '<img src="a.svg" role="img" />' },
  ],
  invalid: [],
});
