export default [
    {
        files: ['**/*.js'],
        linterOptions: { reportUnusedDisableDirectives: 'warn', noInlineConfig: false },
        settings: { react: { version: '16.0' } },
        languageOptions: { globals: { knownGlobal: 'readonly', writableGlobal: true } },
        rules: { 'react/no-deprecated': 'error' }
    }
];
