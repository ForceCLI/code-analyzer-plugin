// Global ignores: a folder, a folder whose files a negated pattern cannot
// unignore, files that a negated pattern can unignore, and a glob.
const globalIgnores = { ignores: ['dist/', 'build/**', '!build/keep.js', 'logs/**/*', '!logs/keep.js', '**/*.min.js'] };

export default [
    globalIgnores,
    {
        files: ['src/**/*.js'],
        ignores: ['src/lib/**'],
        rules: {
            'no-console': 'error',
            eqeqeq: ['warn', 'smart'],
            'no-magic-numbers': ['error', { ignore: [0, 1] }]
        }
    },
    {
        files: ['**/__tests__/*.js'],
        rules: {
            'no-magic-numbers': 'off',
            'jest/no-conditional-expect': 'off',
            'no-conditional-expect': 'off',
            '@lwc/lwc/no-api-reassignments': 'off'
        }
    },
    {
        // A universal pattern: it applies only to files that another
        // element configures.
        files: ['src/legacy/*'],
        rules: { 'no-var': 'off' }
    },
    {
        ignores: ['src/legacy/**'],
        rules: { 'no-debugger': 'warn' }
    }
];
