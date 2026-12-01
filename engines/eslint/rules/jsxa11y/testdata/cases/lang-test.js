// Cases written for this port: code that makes the installed rule throw,
// language tags whose subtags are names of Object.prototype, and language
// tags for each check of language-tags' Tag.prototype.errors.
// generate/extract-react-rule-cases.js records them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules.lang;

const valid = [
  'en', ' EN-us ', 'zh-min-nan', 'en-gb-oed', 'sgn-be-fr', 'zh-yue', 'sr-Latn-RS',
  'de-DE-1901', 'en-a-bbb-x-a-ccc', 'en-x-abcdefgh', 'qaa..qtz', 'de-DE-u-co-phonebk',
  'Ka', 'es-419', 'zh-Hant-TW', 'ja-Jpan', 'en-US-a', 'en-US-x',
];
const invalid = [
  'i-klingon', 'iw', 'en-Latn', 'de-1901-1901', 'de-1901-1996', 'en-US-GB',
  'en-Latn-Latn', 'US-en', 'en-US-Latn', 'zh-yue-yue', 'en-x-abcdefghi', 'x-whatever',
  'en-constructor', 'constructor', 'hasOwnProperty-en', '__proto__', 'en-__proto__',
  'en-toString', 'en-valueOf-US', 'qaa', '', ' ', 'en--US', '-en', 'en-',
  'en-us-a-toolongvalue', 'ar-aao', 'aao', 'İ', 'en-K',
];

new RuleTester().run('lang', rule, {
  valid: [
    ...valid.map((tag) => ({ code: `<html lang=${JSON.stringify(tag)} />` })),
    { code: '<html lang={null} />' },
    { code: '<html lang={foo} />' },
  ],
  invalid: [
    ...invalid.map((tag) => ({ code: `<html lang=${JSON.stringify(tag)} />`, errors: 1 })),
    { code: '<html lang />', errors: 1 },
    { code: '<html lang={1} />', errors: 1 },
    { code: '<html lang={true} />', errors: 1 },
    { code: '<html lang={["en"]} />', errors: 1 },
    { code: '<div lang />', errors: 1 },
    { code: '<html LANG={false} />', errors: 1 },
  ],
});
