// Cases written for this port: the diagnostics of ValidateNoSetStateInRender,
// ValidateNoSetStateInEffects and ValidateNoDerivedComputationsInEffects
// (phase 7 of CHECKLIST.md), for the rules set-state-in-render,
// set-state-in-effect and no-deriving-state-in-effects, on code paths that
// the compiler's fixtures do not reach. extract-react-compiler-cases.js
// lints each case with all compiler rules on; the expected messages are
// what it records, not the lists below.
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

new RuleTester().run('set-state-in-render', plugin.default.rules['set-state-in-render'], {
	valid: [
		{
			name: 'a setState called in an event handler',
			code: `function Component() {
	const [count, setCount] = useState(0);
	const onClick = () => setCount(count + 1);
	return <button onClick={onClick}>{count}</button>;
}`,
		},
		{
			name: 'a local function that calls setState conditionally, called during render',
			code: `function Component(props) {
	const [value, setValue] = useState(0);
	const update = () => {
		if (props.ready) {
			setValue(props.value);
		}
	};
	update();
	return <div>{value}</div>;
}`,
		},
	],
	invalid: [
		{
			name: 'a setState stored in another variable and called',
			code: `function Component() {
	const [value, setValue] = useState(0);
	let set = setValue;
	set(1);
	return <div>{value}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a function stored in a variable that calls setState unconditionally, then called',
			code: `function Component() {
	const [value, setValue] = useState(0);
	const reset = () => {
		setValue(0);
	};
	let again = reset;
	again();
	return <div>{value}</div>;
}`,
			errors: 1,
		},
		{
			name: 'an object method that calls setState, called through a local function',
			code: `function Component() {
	const [value, setValue] = useState(0);
	const nested = () => {
		const inner = () => setValue(2);
		inner();
	};
	nested();
	return <div>{value}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a setState called inside a useCallback body that is called during render',
			code: `function Component(props) {
	const [value, setValue] = useState(0);
	const memo = useMemo(() => {
		setValue(props.value);
		return props.value * 2;
	}, [props.value]);
	return <div>{memo}{value}</div>;
}`,
			errors: 1,
		},
		{
			name: 'an unconditional setState with the keyed-state option',
			code: `function Component(props) {
	const [value, setValue] = useState(props.initial);
	setValue(props.next);
	return <div>{value}</div>;
}`,
			options: [{environment: {enableUseKeyedState: true}}],
			errors: 1,
		},
	],
});

new RuleTester().run('set-state-in-effect', plugin.default.rules['set-state-in-effect'], {
	valid: [
		{
			name: 'a setState in a callback that the effect subscribes',
			code: `function Component({source}) {
	const [value, setValue] = useState(null);
	useEffect(() => {
		const unsubscribe = source.subscribe(next => setValue(next));
		return unsubscribe;
	}, [source]);
	return <div>{value}</div>;
}`,
		},
		{
			name: 'a setState in a block controlled by a ref value',
			code: `function Component() {
	const ref = useRef(null);
	const [visible, setVisible] = useState(false);
	useEffect(() => {
		if (ref.current) {
			setVisible(true);
		}
	}, []);
	return <div ref={ref}>{String(visible)}</div>;
}`,
		},
		{
			name: 'a setState of a value merged from a ref in a conditional',
			code: `function Component(props) {
	const ref = useRef(null);
	const [size, setSize] = useState(0);
	useLayoutEffect(() => {
		let measured;
		if (props.horizontal) {
			measured = ref.current.offsetWidth;
		} else {
			measured = ref.current.offsetHeight;
		}
		setSize(measured);
	}, [props.horizontal]);
	return <div ref={ref}>{size}</div>;
}`,
		},
		{
			name: 'a setState of a value that a ref value is stored into',
			code: `function Component() {
	const ref = useRef(null);
	const [sizes, setSizes] = useState([]);
	useEffect(() => {
		const list = [];
		list.push(ref.current.offsetWidth);
		setSizes(list);
	}, []);
	return <div ref={ref}>{sizes.length}</div>;
}`,
		},
	],
	invalid: [
		{
			name: 'a setState in a useInsertionEffect and in a React.useEffect',
			code: `import * as React from 'react';
function Component(props) {
	const [a, setA] = React.useState(0);
	const [b, setB] = React.useState(0);
	React.useInsertionEffect(() => {
		setA(props.a);
	});
	React.useEffect(() => {
		setB(props.b);
	});
	return <div>{a}{b}</div>;
}`,
			errors: 2,
		},
		{
			name: 'a setState through a useEffectEvent function called by the effect',
			code: `import {useEffect, useEffectEvent, useState} from 'react';
function Component(props) {
	const [value, setValue] = useState(0);
	const onChange = useEffectEvent(() => {
		setValue(props.value);
	});
	useEffect(() => {
		onChange();
	}, []);
	return <div>{value}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a setState through a local function passed to the effect',
			code: `function Component(props) {
	const [value, setValue] = useState(0);
	const sync = () => {
		setValue(props.value);
	};
	const effect = sync;
	useEffect(effect, [props.value]);
	return <div>{value}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a setState in a block controlled by a ref value when refs are not allowed',
			code: `function Component() {
	const ref = useRef(null);
	const [visible, setVisible] = useState(false);
	useEffect(() => {
		if (ref.current) {
			setVisible(true);
		}
	}, []);
	return <div ref={ref}>{String(visible)}</div>;
}`,
			options: [{environment: {enableAllowSetStateFromRefsInEffects: false}}],
			errors: 1,
		},
		{
			name: 'a setState in an effect with the verbose message',
			code: `function Component(props) {
	const [value, setValue] = useState(0);
	useEffect(() => {
		setValue(props.value);
	}, [props.value]);
	return <div>{value}</div>;
}`,
			options: [{environment: {enableVerboseNoSetStateInEffect: true}}],
			errors: 1,
		},
	],
});

new RuleTester().run('no-deriving-state-in-effects', plugin.default.rules['no-deriving-state-in-effects'], {
	valid: [
		{
			name: 'an effect that sets state from only one of its dependencies',
			code: `function Component({a, b}) {
	const [value, setValue] = useState(0);
	useEffect(() => {
		setValue(a);
	}, [a, b]);
	return <div>{value}</div>;
}`,
		},
		{
			name: 'an effect with a loop',
			code: `function Component({items}) {
	const [total, setTotal] = useState(0);
	useEffect(() => {
		let sum = 0;
		for (const item of items) {
			sum += item;
		}
		setTotal(sum);
	}, [items]);
	return <div>{total}</div>;
}`,
		},
		{
			name: 'an effect that branches on a dependency',
			code: `function Component({value}) {
	const [label, setLabel] = useState('');
	useEffect(() => {
		if (value) {
			setLabel('on');
		}
	}, [value]);
	return <div>{label}</div>;
}`,
		},
		{
			name: 'an effect whose dependency list has a spread',
			code: `function Component({value, rest}) {
	const [label, setLabel] = useState('');
	useEffect(() => {
		setLabel(value);
	}, [value, ...rest]);
	return <div>{label}</div>;
}`,
		},
		{
			name: 'an effect that does not use one of its dependencies',
			code: `function Component({value, other}) {
	const [label, setLabel] = useState('');
	useEffect(() => {
		setLabel(String(42));
	}, [value, other]);
	return <div>{label}</div>;
}`,
		},
	],
	invalid: [
		{
			name: 'state computed from a property, a template literal and a call of the dependencies',
			code: `function Component({user, suffix}) {
	const [label, setLabel] = useState('');
	useEffect(() => {
		setLabel(\`\${user.name.toUpperCase()} \${suffix}\`);
	}, [user, suffix]);
	return <div>{label}</div>;
}`,
			errors: 1,
		},
		{
			name: 'state computed in a conditional expression from the dependencies',
			code: `function Component({a, b}) {
	const [value, setValue] = useState(0);
	useEffect(() => {
		setValue(a > 0 ? a : b);
	}, [a, b]);
	return <div>{value}</div>;
}`,
			errors: 1,
		},
		{
			name: 'state computed with React.useEffect from local copies of the dependencies',
			code: `import * as React from 'react';
function Component(props) {
	const first = props.first;
	const last = props.last;
	const [name, setName] = React.useState('');
	React.useEffect(() => {
		setName(first + ' ' + last);
	}, [first, last]);
	return <div>{name}</div>;
}`,
			errors: 1,
		},
		{
			name: 'two setState calls computed from the dependencies',
			code: `function Component({count}) {
	const [double, setDouble] = useState(0);
	const [triple, setTriple] = useState(0);
	useEffect(() => {
		setDouble(count * 2);
		setTriple(count * 3);
	}, [count]);
	return <div>{double}{triple}</div>;
}`,
			errors: 2,
		},
	],
});
