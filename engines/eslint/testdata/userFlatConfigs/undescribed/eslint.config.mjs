export default [
	{
		files: ['**/*.js'],
		settings: { jest: { version: 27 } },
		rules: {
			'@lwc/lwc-platform/no-dynamic-import': 'error',
			'@lwc/lwc-platform/no-dynamic-import-relative-path-string': 'error',
			'@lwc/lwc-platform/valid-offline-wire': ['error', { adapters: [{ module: 'lightning/uiRecordApi', identifier: 'getRecord' }], ignoredadapters: [] }],
			'import/no-unresolved': 'error',
			'jest/no-deprecated-functions': 'error',
			'no-new-object': 'error',
			'wrap-iife': 'error',
			'@lwc/lwc/no-dupe-class-members': 'error'
		}
	},
	{
		files: ['**/*.jsx'],
		rules: {
			'jsx-a11y/control-has-associated-label': 'error',
			'jsx-a11y/label-has-for': 'error',
			'react/jsx-uses-react': 'error',
			'react/react-in-jsx-scope': 'error'
		}
	}
];
