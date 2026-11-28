// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['heading-has-content'];

new RuleTester().run('heading-has-content', rule, {
  valid: [
    { code: '<input type="true" />', options: [{ components: ['input'] }] },
  ],
  invalid: [],
});
