// Cases written for this port: the diagnostics of ValidateNoRefAccessInRender
// (phase 7 of CHECKLIST.md, rule refs) for code paths that the compiler's
// fixtures do not reach: refs in arrays and objects that are destructured
// or joined at a phi, computed stores to a ref, null checks with the ref
// value on the right, guard values used outside an if statement, joins of
// guards of different refs, and refs passed to a state setter, whose
// signature freezes its argument. extract-react-compiler-cases.js lints
// each case with all compiler rules on; the expected messages are what it
// records, not the lists below.
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

new RuleTester().run('refs', plugin.default.rules.refs, {
	valid: [
		{
			name: 'a null check with the ref value on the right initializes the ref',
			code: `function Component(props) {
	const ref = useRef(null);
	if (null == ref.current) {
		ref.current = props.value;
	}
	return <div />;
}`,
		},
		{
			name: 'a ref passed to a state setter in a branch',
			code: `function Component(props) {
	const [state, setState] = useState(null);
	const ref = useRef(null);
	if (props.cond) {
		setState(ref);
	}
	return <div>{state}</div>;
}`,
		},
		{
			name: 'a guard joined with null and used as an if test',
			code: `function Component(props) {
	const ref = useRef(null);
	const isEmpty = props.a ? ref.current == null : null;
	if (isEmpty) {
		ref.current = props.value;
	}
	return <div />;
}`,
		},
	],
	invalid: [
		{
			name: 'a ref value passed to a state setter',
			code: `function Component(props) {
	const [state, setState] = useState(null);
	const ref = useRef(null);
	if (props.cond) {
		setState(ref.current);
	}
	return <div>{state}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a ref destructured from an array, read during render',
			code: `function Component() {
	const ref = useRef(0);
	const [r] = [ref];
	return <div>{r.current}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a ref destructured from an object, written during render',
			code: `function Component(props) {
	const ref = useRef(0);
	const {r} = {r: ref};
	r.current = props.value;
	return <div />;
}`,
			errors: 1,
		},
		{
			name: 'a computed store to a ref during render',
			code: `function Component(props) {
	const ref = useRef({});
	ref[props.key] = props.value;
	return <div />;
}`,
			errors: 1,
		},
		{
			name: 'a computed store of a ref value into an object',
			code: `function Component(props) {
	const ref = useRef(null);
	const object = {};
	object[props.key] = ref.current;
	return <div>{object}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a guard value rendered instead of tested',
			code: `function Component() {
	const ref = useRef(null);
	const isEmpty = ref.current == null;
	return <div>{String(isEmpty)}</div>;
}`,
			errors: 1,
		},
		{
			name: 'guards of two refs joined at a phi',
			code: `function Component(props) {
	const ref1 = useRef(null);
	const ref2 = useRef(null);
	const isEmpty = props.a ? ref1.current == null : ref2.current == null;
	if (isEmpty) {
		ref1.current = props.value;
	}
	return <div />;
}`,
			errors: 1,
		},
		{
			name: 'one of two refs chosen at a phi and read',
			code: `function Component(props) {
	const ref1 = useRef(null);
	const ref2 = useRef(null);
	const ref = props.a ? ref1 : ref2;
	return <div>{ref.current}</div>;
}`,
			errors: 1,
		},
		{
			name: 'objects holding different refs joined at a phi and read',
			code: `function Component(props) {
	const ref1 = useRef(null);
	const ref2 = useRef(null);
	const holder = props.a ? {ref: ref1} : {ref: ref2};
	return <div>{holder.ref.current}</div>;
}`,
			errors: 1,
		},
		{
			name: 'an array of refs joined with a function that reads a ref',
			code: `function Component(props) {
	const ref = useRef(null);
	let value = [ref];
	if (props.a) {
		value = () => ref.current;
	}
	return <Child value={value} />;
}`,
			errors: 1,
		},
		{
			name: 'two functions joined at a phi, one reading a ref, called during render',
			code: `function Component(props) {
	const ref = useRef(null);
	const read = props.a ? () => ref.current : () => props.b;
	return <div>{read()}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a ref value joined with an array holding the ref',
			code: `function Component(props) {
	const ref = useRef(null);
	let value = [ref];
	if (props.a) {
		value = ref.current;
	}
	return <div>{value}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a ref or its value chosen at a phi and rendered',
			code: `function Component(props) {
	const ref = useRef(null);
	const value = props.a ? ref : ref.current;
	return <div>{value}</div>;
}`,
			errors: 1,
		},
		{
			name: 'an array holding a ref or a function chosen at a phi and passed as a prop',
			code: `function Component(props) {
	const ref = useRef(null);
	const value = props.a ? [ref] : () => props.b;
	return <Child value={value} />;
}`,
			errors: 0,
		},
		{
			name: 'null, a guard or a ref chosen at phis and used as if tests',
			code: `function Component(props) {
	const ref = useRef(null);
	const a = props.a ? null : ref.current == null;
	const b = props.b ? ref : ref.current == null;
	const c = props.c ? ref.current == null : ref;
	if (a) {
		ref.current = props.value;
	}
	if (b || c) {
		ref.current = props.other;
	}
	return <div />;
}`,
			errors: 1,
		},
		{
			name: 'a negated ref value used to initialize the ref',
			code: `function Component(props) {
	const ref = useRef(null);
	if (!ref.current) {
		ref.current = props.value;
	}
	return <div />;
}`,
			errors: 1,
		},
		{
			name: 'a ref passed to a function in a TypeScript file',
			filename: 'Component.tsx',
			code: `function Component(props: {value: number}) {
	const ref = useRef<number | null>(null);
	consume(ref);
	return <div>{props.value}</div>;
}`,
			errors: 1,
		},
	],
});
