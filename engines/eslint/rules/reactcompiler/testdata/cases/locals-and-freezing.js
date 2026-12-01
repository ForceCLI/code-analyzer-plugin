// Cases written for this port: the diagnostics of
// ValidateLocalsNotReassignedAfterRender and
// ValidateNoFreezingKnownMutableFunctions (phase 7 of CHECKLIST.md), both
// reported by the immutability rule: reassignments of locals in async
// functions and in functions that reach a frozen place through locals,
// object methods, returns and calls that do not alias their arguments, and
// functions with known mutations of locals passed where a frozen value is
// expected. extract-react-compiler-cases.js lints each case with all
// compiler rules on; the expected messages are what it records, not the
// lists below.
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

new RuleTester().run('immutability', plugin.default.rules.immutability, {
	valid: [
		{
			name: 'a local reassigned by a function that is only called during render',
			code: `function Component(props) {
	let total = 0;
	const add = (n) => {
		total = total + n;
	};
	add(props.a);
	add(props.b);
	return <div>{total}</div>;
}`,
		},
		{
			name: 'a function that mutates a ref passed to JSX',
			code: `function Component() {
	const ref = useRef([]);
	const onClick = () => {
		ref.current.push(1);
	};
	return <button onClick={onClick} />;
}`,
		},
		{
			name: 'a function that reassigns a local passed to a call that does not alias it',
			code: `function Component() {
	let count = 0;
	const increment = () => {
		count = count + 1;
	};
	console.log(increment);
	return <div>{count}</div>;
}`,
		},
		{
			name: 'a function that conditionally mutates an argument passed to JSX',
			code: `function Component(props) {
	const onChange = (list) => {
		list.push(props.value);
	};
	return <Input onChange={onChange} />;
}`,
		},
	],
	invalid: [
		{
			name: 'an async arrow function that reassigns a local after an await',
			code: `function Component() {
	let value = null;
	const load = async () => {
		value = await fetchValue();
	};
	useEffect(() => {
		load();
	}, []);
	return <div>{String(value)}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a function inside an async function that reassigns a local',
			code: `function useLoader() {
	const [data, setData] = useState(null);
	let status = 'idle';
	const run = async () => {
		const done = () => {
			status = 'done';
		};
		setData(await work());
		done();
	};
	return [data, run];
}`,
			errors: 1,
		},
		{
			name: 'an async function expression that reassigns a local',
			code: `function Component(props) {
	let result;
	const submit = async function () {
		result = await save(props.data);
	};
	return <Form onSubmit={submit} />;
}`,
			errors: 1,
		},
		{
			name: 'a function that reassigns a local, stored in another local and passed to JSX',
			code: `function Component() {
	let clicked = false;
	const handler = () => {
		clicked = true;
	};
	const onClick = handler;
	return <button onClick={onClick}>{String(clicked)}</button>;
}`,
			errors: 1,
		},
		{
			name: 'an object method that reassigns a local, passed to a hook',
			code: `function Component() {
	let latest = null;
	const callbacks = {
		update(x) {
			latest = x;
		},
	};
	useSubscription(callbacks);
	return <div>{latest}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a hook that returns a function that reassigns a local',
			code: `function useCounter() {
	const [step] = useState(1);
	let count = 0;
	const increment = () => {
		count += step;
	};
	return increment;
}`,
			errors: 1,
		},
		{
			name: 'a function that calls another function that reassigns a local',
			code: `function Component() {
	let flag = false;
	const setFlag = () => {
		flag = true;
	};
	const onClick = () => {
		setFlag();
	};
	return <button onClick={onClick}>{String(flag)}</button>;
}`,
			errors: 1,
		},
		{
			name: 'a function that reassigns a local, put in an array passed to JSX',
			code: `function Component() {
	let selected = null;
	const select = (item) => {
		selected = item;
	};
	const handlers = [select];
	return <List handlers={handlers} selected={selected} />;
}`,
			errors: 1,
		},
		{
			name: 'a function that mutates a local map passed to a hook',
			code: `function Component() {
	const cache = new Map();
	const onClick = () => {
		cache.set('key', 'value');
	};
	useHook(onClick);
	return <div />;
}`,
			errors: 1,
		},
		{
			name: 'a function that mutates a local array passed to JSX',
			code: `function Component(props) {
	const items = [];
	const add = () => {
		items.push(props.item);
	};
	return <Button onClick={add} items={items} />;
}`,
			errors: 1,
		},
		{
			name: 'a function that calls a function with a known mutation, passed to JSX',
			code: `function Component() {
	const seen = new Set();
	const record = (x) => {
		seen.add(x);
	};
	const onClick = (e) => {
		record(e.target);
	};
	return <button onClick={onClick} />;
}`,
			errors: 1,
		},
		{
			name: 'a function with a known mutation stored in a local and returned from a hook',
			code: `function useRegistry() {
	const context = useContext(RegistryContext);
	const registry = new Map(context);
	const register = (key, value) => {
		registry.set(key, value);
	};
	const api = register;
	return api;
}`,
			errors: 1,
		},
		{
			name: 'a function that assigns a property of a local object, passed to an effect',
			code: `function Component(props) {
	const state = {count: 0};
	const update = () => {
		state.count = props.count;
	};
	useEffect(update);
	return <div />;
}`,
			errors: 1,
		},
	],
});
