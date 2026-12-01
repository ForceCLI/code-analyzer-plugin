// Cases written for this port: the diagnostics of
// ValidateExhaustiveDependencies (phase 7 of CHECKLIST.md) that the
// compiler's fixtures do not reach: effect dependencies with each value
// of the validateExhaustiveEffectDependencies option, in TypeScript files
// (whose locations have offsets, so the diagnostics carry a suggestion),
// for useLayoutEffect, useInsertionEffect and React.useEffect, with
// globals, stable values, useEffectEvent functions, overly precise and
// optional dependencies; and memoization dependencies of useCallback
// whose dependency is a conditionally assigned value.
// extract-react-compiler-cases.js lints each case with all compiler rules
// on; the expected messages are what it records, not the lists below.
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

const all = [{environment: {validateExhaustiveEffectDependencies: 'all'}}];
const missingOnly = [{environment: {validateExhaustiveEffectDependencies: 'missing-only'}}];
const extraOnly = [{environment: {validateExhaustiveEffectDependencies: 'extra-only'}}];

const missingAndExtra = `import {useEffect, useState} from 'react';
function Component(props: {a: number; b: {c: string}}) {
	const [count, setCount] = useState(0);
	useEffect(() => {
		log(props.a, props.b.c, count);
	}, [props.b.c, props.x, count]);
	return <div>{count}</div>;
}`;

new RuleTester().run('exhaustive-effect-dependencies', plugin.default.rules['exhaustive-effect-dependencies'], {
	valid: [
		{
			name: 'an effect whose dependencies are exhaustive',
			filename: 'Exhaustive.tsx',
			options: all,
			code: `import {useEffect} from 'react';
function Component(props: {a: number}) {
	useEffect(() => {
		log(props.a);
	}, [props.a]);
	return <div />;
}`,
		},
		{
			name: 'an effect that lists a setState function it calls, which it may omit',
			filename: 'SetState.tsx',
			options: all,
			code: `import {useEffect, useState} from 'react';
function Component(props: {a: number}) {
	const [value, setValue] = useState(0);
	useEffect(() => {
		setValue(props.a);
	}, [props.a]);
	return <div>{value}</div>;
}`,
		},
	],
	invalid: [
		{
			name: 'missing and extra effect dependencies, all reported',
			filename: 'MissingAndExtra.tsx',
			options: all,
			code: missingAndExtra,
			errors: 1,
		},
		{
			name: 'missing and extra effect dependencies, missing ones reported',
			filename: 'MissingOnly.tsx',
			options: missingOnly,
			code: missingAndExtra,
			errors: 1,
		},
		{
			name: 'missing and extra effect dependencies, extra ones reported',
			filename: 'ExtraOnly.tsx',
			options: extraOnly,
			code: missingAndExtra,
			errors: 1,
		},
		{
			name: 'missing and extra effect dependencies in a JavaScript file, without a suggestion',
			filename: 'MissingAndExtra.js',
			options: all,
			code: `import {useEffect, useState} from 'react';
function Component(props) {
	const [count, setCount] = useState(0);
	useEffect(() => {
		log(props.a, props.b.c, count);
	}, [props.b.c, props.x, count]);
	return <div>{count}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a global listed as an effect dependency',
			filename: 'GlobalDependency.tsx',
			options: all,
			code: `import {useLayoutEffect} from 'react';
function Component(props: {a: number}) {
	useLayoutEffect(() => {
		log(props.a, window.innerWidth);
	}, [props.a, window]);
	return <div />;
}`,
			errors: 1,
		},
		{
			name: 'an overly precise effect dependency',
			filename: 'OverlyPrecise.tsx',
			options: all,
			code: `import {useInsertionEffect} from 'react';
function Component(props: {item: {id: number; name: string}}) {
	const item = props.item;
	useInsertionEffect(() => {
		save(item);
	}, [item.id]);
	return <div />;
}`,
			errors: 1,
		},
		{
			name: 'a function from useEffectEvent listed as an effect dependency',
			filename: 'EffectEvent.tsx',
			options: all,
			code: `import {useEffect, useEffectEvent} from 'react';
function Component(props: {url: string; onLoad: () => void}) {
	const onLoad = useEffectEvent(() => {
		props.onLoad();
	});
	useEffect(() => {
		fetch(props.url).then(() => onLoad());
	}, [props.url, onLoad]);
	return <div />;
}`,
			errors: 1,
		},
		{
			name: 'a reactive stable value missing from the dependencies of React.useEffect',
			filename: 'ReactiveSetter.tsx',
			options: all,
			code: `import * as React from 'react';
function Component(props: {cond: boolean}) {
	const [a, setA] = React.useState(0);
	const [b, setB] = React.useState(0);
	const setter = props.cond ? setA : setB;
	React.useEffect(() => {
		setter(1);
	}, []);
	return <div>{a + b}</div>;
}`,
			errors: 1,
		},
		{
			name: 'an optional chain missing from the effect dependencies',
			filename: 'OptionalChain.tsx',
			options: all,
			code: `import {useEffect} from 'react';
function Component(props: {user?: {name: string}; other: number}) {
	useEffect(() => {
		log(props.user?.name);
	}, [props.other]);
	return <div />;
}`,
			errors: 1,
		},
		{
			name: 'an effect dependency on a ref that is not read',
			filename: 'UnusedRef.tsx',
			options: all,
			code: `import {useEffect, useRef} from 'react';
function Component(props: {a: number}) {
	const ref = useRef(null);
	useEffect(() => {
		log(props.a);
	}, [props.a, ref]);
	return <div ref={ref} />;
}`,
			errors: 1,
		},
	],
});

new RuleTester().run('memo-dependencies', plugin.default.rules['memo-dependencies'], {
	valid: [
		{
			name: 'a memoized value with exhaustive dependencies, effect validation off',
			filename: 'MemoExhaustive.tsx',
			code: `import {useMemo, useEffect} from 'react';
function Component(props: {a: number; b: number}) {
	const sum = useMemo(() => props.a + props.b, [props.a, props.b]);
	useEffect(() => {
		log(sum, props.a);
	}, []);
	return <div>{sum}</div>;
}`,
		},
	],
	invalid: [
		{
			name: 'a callback that reads a conditionally assigned value it does not list',
			filename: 'ConditionalValue.tsx',
			code: `import {useCallback} from 'react';
function Component(props: {cond: boolean; a: number; b: number}) {
	let value;
	if (props.cond) {
		value = props.a;
	} else {
		value = props.b;
	}
	const onClick = useCallback(() => {
		log(value);
	}, []);
	return <button onClick={onClick} />;
}`,
			errors: 1,
		},
		{
			name: 'a memoized value whose dependency list names a global and an array element',
			filename: 'GlobalAndElement.tsx',
			code: `import {useMemo} from 'react';
function Component(props: {items: Array<number>}) {
	const first = useMemo(() => props.items[0] * 2, [props.items[0], Math]);
	return <div>{first}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a memoized value that reads a ref and lists its current value',
			filename: 'RefCurrent.tsx',
			code: `import {useMemo, useRef} from 'react';
function Component(props: {a: number}) {
	const ref = useRef(0);
	const value = useMemo(() => props.a + ref.current, [ref.current]);
	return <div>{value}</div>;
}`,
			errors: 1,
		},
	],
});
