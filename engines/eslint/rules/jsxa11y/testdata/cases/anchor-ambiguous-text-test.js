// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['anchor-ambiguous-text'];

new RuleTester().run('anchor-ambiguous-text', rule, {
  valid: [
    { code: '<a aria-label>here</a>' },
    { code: '<a aria-label={1}>here</a>' },
    { code: '<a aria-label={0}>here</a>' },
    { code: '<a><img alt={2} /></a>' },
    { code: '<a><img alt /></a>' },
  ],
  invalid: [
    { code: '<a aria-label>here</a>', options: [{ words: ['true'] }], errors: 1 },
    { code: '<a aria-label={1}>here</a>', options: [{ words: ['1'] }], errors: 1 },
    { code: '<a><img alt={2} /></a>', options: [{ words: ['2'] }], errors: 1 },
    { code: '<a>Click\n\t Here!</a>', errors: 1 },
    { code: '<a>İ</a>', options: [{ words: ['i̇'] }], errors: 1 },
    { code: '<a>{"here"}</a>', options: [{ words: [''] }], errors: 1 },
    { code: '<a><>here</></a>', options: [{ words: [''] }], errors: 1 },
  ],
});
