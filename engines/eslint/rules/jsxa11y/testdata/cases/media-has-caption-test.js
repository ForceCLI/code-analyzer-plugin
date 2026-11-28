// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['media-has-caption'];

new RuleTester().run('media-has-caption', rule, {
  valid: [
    { code: '<video><track kind="true" /></video>' },
    { code: '<video><track kind={1} /></video>' },
    { code: '<video><track kind={["captions"]} /></video>' },
    { code: '<video><track kind="Captions" /></video>' },
  ],
  invalid: [],
});
