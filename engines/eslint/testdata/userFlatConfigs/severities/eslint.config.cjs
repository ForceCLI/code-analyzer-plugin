'use strict';

const sharedRules = {
    'no-unused-vars': ['error', { args: 'none' }],
    'no-console': 2,
    'no-debugger': 'warn',
    'no-alert': 1,
    'prefer-const': ['warn'],
    'no-undef': 'off',
    'no-var': 0,
    curly: ['error', 'multi'],
    'new-cap': ['error', { capIsNew: false }],
    'max-params': ['error', 2]
};

module.exports = [
    {
        files: ['**/*.js'],
        rules: sharedRules
    },
    {
        files: ['force-app/**/*.js'],
        rules: {
            '@lwc/lwc/no-inner-html': 'warn',
            '@lwc/lwc/no-async-operation': ['off'],
            'no-unused-vars': 'warn'
        }
    },
    {
        files: ['scripts/**'],
        rules: { 'no-console': 'off' }
    }
];
