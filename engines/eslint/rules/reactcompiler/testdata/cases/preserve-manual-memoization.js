// Cases written for this port: the diagnostics of
// ValidatePreservedManualMemoization (phase 9 of CHECKLIST.md, rule
// preserve-manual-memoization) for code paths that the compiler's fixtures
// reach rarely or not at all. The fixtures' messages cover inferred
// dependencies that differ from the source's, that are less specific or
// missing from the source, dependencies mutated after the useMemo and
// values not memoized in the output. These cases add an inferred
// dependency that reads ref.current where the source lists a ref.current
// that is shorter, a plain access inferred where the source lists an
// optional one, a source list with a global, an empty source list, a
// useMemo with two returns whose inlined value is reassigned and then
// mutated, a dependency on a property of a value of an earlier scope, a
// value declared inside the memoized block (not a dependency), and a
// useMemo whose dependency list ValidateExhaustiveDependencies rejects,
// which the validator skips. Most cases turn off
// validateExhaustiveMemoizationDependencies, which otherwise reports the
// list first and makes the validator skip the block.
// extract-react-compiler-cases.js lints each case with all compiler rules
// on; the expected messages are what it records, not the lists below.
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

const withoutExhaustiveDependencies = [{environment: {validateExhaustiveMemoizationDependencies: false}}];

new RuleTester().run('preserve-manual-memoization', plugin.default.rules['preserve-manual-memoization'], {
	valid: [
		{
			name: 'a useMemo whose dependencies match',
			code: `function Component(props) {
	const value = useMemo(() => [props.a], [props.a]);
	return <div>{value}</div>;
}`,
		},
		{
			name: 'a scope that depends on a value declared inside the memoized block',
			code: `function Component(props) {
	const value = useMemo(() => {
		const x = makeObject(props.a);
		const y = [x];
		return y;
	}, [props.a]);
	return <div>{value}</div>;
}`,
			options: withoutExhaustiveDependencies,
		},
		{
			name: 'a useMemo whose dependency list the exhaustive dependencies validation rejects',
			code: `function Component(props) {
	const value = useMemo(() => [props.a], [props.b]);
	return <div>{value}</div>;
}`,
		},
	],
	invalid: [
		{
			name: 'an inferred dependency on a property of ref.current where the source lists ref.current',
			code: `function useHook(props) {
	const value = useMemo(() => [props.ref.current.a], [props.ref.current]);
	return value;
}`,
			options: withoutExhaustiveDependencies,
			errors: [{message: /./}],
		},
		{
			name: 'a plain property access inferred where the source lists an optional one',
			code: `function Component(props) {
	const value = useMemo(() => [props.a.b], [props.a?.b]);
	return <div>{value}</div>;
}`,
			options: withoutExhaustiveDependencies,
			errors: [{message: /./}],
		},
		{
			name: 'a source dependency list with a global',
			code: `function Component(props) {
	const value = useMemo(() => [props.a], [GLOBAL.a]);
	return <div>{value}</div>;
}`,
			options: withoutExhaustiveDependencies,
			errors: [{message: /./}],
		},
		{
			name: 'an empty source dependency list',
			code: `function Component(props) {
	const value = useMemo(() => <div>{[props.a]}</div>, []);
	return value;
}`,
			options: withoutExhaustiveDependencies,
			errors: [{message: /./}],
		},
		{
			name: 'a useMemo with two returns whose value is mutated afterwards',
			code: `function Component(props) {
	const value = useMemo(() => {
		if (props.cond) {
			return [props.a];
		}
		return [props.b];
	}, [props.cond, props.a, props.b]);
	mutate(value);
	return <div>{value}</div>;
}`,
			options: [{environment: {validateExhaustiveMemoizationDependencies: false, enablePreserveExistingMemoizationGuarantees: false}}],
			errors: [{message: /./}],
		},
		{
			name: 'a dependency on a property of a value of an earlier scope',
			code: `function Component(props) {
	const x = [props.a];
	const value = useMemo(() => [x.length], [props.a]);
	return <div>{value}</div>;
}`,
			options: withoutExhaustiveDependencies,
			errors: [{message: /./}],
		},
	],
});
