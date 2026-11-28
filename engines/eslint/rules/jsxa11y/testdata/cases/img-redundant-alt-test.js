// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['img-redundant-alt'];

new RuleTester().run('img-redundant-alt', rule, {
  valid: [
    { code: '<input type="true" alt="image" />', options: [{ components: ['input'] }] },
  ],
  invalid: [],
});
