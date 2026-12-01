// Turns on the 26 React Compiler rules of eslint-plugin-react-hooks for
// JavaScript and TypeScript files. The rules that report nothing with the
// default options get options that make them report; each set of options
// is a compiler run of its own.
export default [
	{
		files: ['**/*.js', '**/*.jsx', '**/*.ts', '**/*.tsx'],
		rules: {
			'react-hooks/capitalized-calls': 'error',
			'react-hooks/error-boundaries': 'error',
			'react-hooks/fbt': 'error',
			'react-hooks/globals': 'error',
			'react-hooks/hooks': 'error',
			'react-hooks/immutability': 'error',
			'react-hooks/incompatible-library': 'error',
			'react-hooks/invariant': 'error',
			'react-hooks/memo-dependencies': 'error',
			'react-hooks/memoized-effect-dependencies': 'error',
			'react-hooks/no-deriving-state-in-effects': 'error',
			'react-hooks/preserve-manual-memoization': 'error',
			'react-hooks/purity': 'error',
			'react-hooks/refs': 'error',
			'react-hooks/set-state-in-effect': 'error',
			'react-hooks/set-state-in-render': 'error',
			'react-hooks/static-components': 'error',
			'react-hooks/syntax': 'error',
			'react-hooks/todo': 'error',
			'react-hooks/unsupported-syntax': 'error',
			'react-hooks/use-memo': 'error',
			'react-hooks/void-use-memo': 'error',
			'react-hooks/config': ['error', { environment: { moduleTypeProvider: 'not a function' } }],
			'react-hooks/gating': ['warn', { dynamicGating: { source: 'flags' } }],
			'react-hooks/rule-suppression': ['error', { environment: { validateExhaustiveMemoizationDependencies: false } }],
			'react-hooks/exhaustive-effect-dependencies': ['error', { environment: { validateExhaustiveEffectDependencies: 'all' } }]
		}
	}
];
