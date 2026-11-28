// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['autocomplete-valid'];

new RuleTester().run('autocomplete-valid', rule, {
  valid: [
    { code: '<input type="true" autocomplete="foo" />' },
    { code: '<input type={1} autocomplete="foo" />' },
    { code: '<input type={["submit"]} autocomplete="foo" />' },
    { code: '<input type={false} autocomplete="foo" />' },
    { code: '<input type="SUBMIT" autocomplete="foo" />' },
    { code: '<input type="text" autocomplete="name webauthn" />' },
    { code: '<input type="text" autocomplete="webauthn" />' },
  ],
  invalid: [],
});
