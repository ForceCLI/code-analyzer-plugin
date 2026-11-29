import js from '@eslint/js';
import globals from 'globals';
import lwcPlugin from '@lwc/eslint-plugin-lwc';
import { defineConfig, globalIgnores } from 'eslint/config';

export default defineConfig([
    globalIgnores(['vendor/']),
    {
        files: ['**/*.js'],
        plugins: { js, '@lwc/lwc': lwcPlugin },
        extends: ['js/recommended'],
        languageOptions: {
            globals: {
                ...globals.jasmine,
                myGlobal: 'readonly'
            }
        },
        rules: {
            'no-unused-vars': 'warn',
            '@lwc/lwc/no-document-query': 'error'
        }
    },
    {
        files: ['src/**/*.spec.js'],
        extends: [js.configs.all],
        rules: { 'no-magic-numbers': 'off', 'sort-keys': ['warn', 'desc'] }
    }
]);
