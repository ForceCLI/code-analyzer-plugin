// Cases written for this port: the diagnostics of the mutation and
// aliasing inference (phase 6 of CHECKLIST.md), for the rules
// incompatible-library, purity, globals and immutability, and code that
// exercises the inference without diagnostics (loops, try/catch, calls of
// local functions, spreads of props). extract-react-compiler-cases.js
// lints each case with all compiler rules on; the expected messages are
// what it records, not the lists below.
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

new RuleTester().run('immutability', plugin.default.rules.immutability, {
	valid: [
		{
			name: 'a loop that pushes to a local array',
			code: `function Component(props) {
	const items = [];
	for (const item of props.items) {
		items.push(item);
	}
	return <List items={items} />;
}`,
		},
		{
			name: 'a try/catch whose catch binding aliases a call result',
			code: `function Component(props) {
	let result;
	try {
		result = compute(props.value);
	} catch (e) {
		result = e;
	}
	return <div>{result}</div>;
}`,
		},
		{
			name: 'a local function that mutates a local value, called during render',
			code: `function Component(props) {
	const list = [];
	const add = (x) => {
		list.push(x);
	};
	add(props.a);
	add(props.b);
	return <List items={list} />;
}`,
		},
		{
			name: 'a spread of props passed to JSX',
			code: `function Component({prop, ...otherProps}) {
	const transformed = transform(prop, otherProps.foo);
	return <Foo {...otherProps} prop={transformed} />;
}`,
		},
		{
			name: 'a hook with async work, a new expression and a while loop',
			code: `function useData(url) {
	const [data, setData] = useState(null);
	useEffect(() => {
		const controller = new AbortController();
		async function load() {
			const response = await fetch(url, {signal: controller.signal});
			setData(await response.json());
		}
		load();
		return () => controller.abort();
	}, [url]);
	let i = 0;
	const parts = [];
	while (i < 3) {
		parts.push(data);
		i++;
	}
	return parts;
}`,
		},
		{
			name: 'a TypeScript component with a method call on a local map',
			filename: 'Component.tsx',
			code: `function Component(props: {keys: string[]}) {
	const map = new Map<string, number>();
	props.keys.forEach((key, index) => map.set(key, index));
	const entries = Array.from(map.entries());
	return <ul>{entries.map(([k, v]) => <li key={k}>{v}</li>)}</ul>;
}`,
		},
	],
	invalid: [
		{
			name: 'a mutation of props',
			code: `function Component(props) {
	props.value = 1;
	return <div>{props.value}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a mutation of a value used in JSX',
			code: `function Component(props) {
	const items = [props.a];
	const element = <List items={items} />;
	items.push(props.b);
	return element;
}`,
			errors: 1,
		},
		{
			name: 'a function expression that mutates props',
			code: `function Component(props) {
	const onClick = () => {
		props.items.push(1);
	};
	return <button onClick={onClick} />;
}`,
			errors: 1,
		},
		{
			name: 'a mutation of state and of context',
			code: `function Component() {
	const [state, setState] = useState({count: 0});
	const theme = useContext(ThemeContext);
	state.count = 1;
	theme.color = 'red';
	return <div style={theme}>{state.count}</div>;
}`,
			errors: 2,
		},
		{
			name: 'an assignment to current of an untyped value',
			code: `function Component(props) {
	const value = useSomething(props);
	value.current = 1;
	return <div>{value.current}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a mutation of a hook argument in a TypeScript hook',
			filename: 'useThing.ts',
			code: `function useThing(options: {count: number}) {
	options.count = options.count + 1;
	return options.count;
}`,
			errors: 1,
		},
	],
});

new RuleTester().run('globals', plugin.default.rules.globals, {
	valid: [],
	invalid: [
		{
			name: 'a reassignment of a module variable during render',
			code: `let renders = 0;
function Component() {
	renders = renders + 1;
	return <div>{renders}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a reassignment of a module variable in a function called during render',
			code: `let cache = null;
function Component(props) {
	const update = () => {
		cache = props.value;
	};
	update();
	return <div />;
}`,
			errors: 1,
		},
	],
});

new RuleTester().run('purity', plugin.default.rules.purity, {
	valid: [],
	invalid: [
		{
			name: 'impure calls during render',
			code: `function Component() {
	const now = Date.now();
	const random = Math.random();
	const time = performance.now();
	return <div>{now + random + time}</div>;
}`,
			errors: 3,
		},
	],
});

new RuleTester().run('incompatible-library', plugin.default.rules['incompatible-library'], {
	valid: [],
	invalid: [
		{
			name: 'React Hook Form watch',
			code: `import {useForm} from 'react-hook-form';
function Component() {
	const form = useForm();
	const name = form.watch('name');
	return <div>{name}</div>;
}`,
			errors: 1,
		},
		{
			name: 'TanStack Table',
			code: `import {useReactTable} from '@tanstack/react-table';
function Component(props) {
	const table = useReactTable({data: props.data, columns: props.columns});
	return <div>{table.getRowModel().rows.length}</div>;
}`,
			errors: 1,
		},
		{
			name: 'TanStack Virtual in a TypeScript file',
			filename: 'List.tsx',
			code: `import {useVirtualizer} from '@tanstack/react-virtual';
function List(props: {count: number}) {
	const virtualizer = useVirtualizer({count: props.count});
	return <div>{virtualizer.getTotalSize()}</div>;
}`,
			errors: 1,
		},
	],
});
