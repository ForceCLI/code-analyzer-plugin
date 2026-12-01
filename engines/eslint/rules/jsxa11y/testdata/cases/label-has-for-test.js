// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['label-has-for'];

new RuleTester().run('label-has-for', rule, {
  valid: [
    { code: '<label><input type={1} /></label>', options: [{ allowChildren: true }] },
    { code: '<label htmlFor="a"><input type="true" /></label>', options: [{ allowChildren: true }] },
    { code: '<label><input type="text" /></label>', options: [{ allowChildren: true }] },
    { code: '<label><input type="hidden" /></label>', options: [{ allowChildren: true }] },
    { code: '<label><input type={1} /></label>' },
  ],
  invalid: [],
});
