// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['control-has-associated-label'];

new RuleTester().run('control-has-associated-label', rule, {
  valid: [
    { code: '<input type="true" />' },
    { code: '<input type={1} />' },
    { code: '<input type="hidden" />' },
    { code: '<input type="true" aria-label="Save" />' },
    { code: '<div type="true" role="button" />' },
  ],
  invalid: [],
});
