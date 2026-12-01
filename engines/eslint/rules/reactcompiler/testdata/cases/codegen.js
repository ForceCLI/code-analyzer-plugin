// Cases written for this port: code that reaches the parts of
// CodegenReactiveFunction.ts (phase 10 of CHECKLIST.md) that the compiler's
// fixtures reach rarely or not at all. The rule invariant reports the
// Invariant errors that codegen raises for a for statement whose init is
// not a variable declaration and for a for..in or for..of loop that
// assigns a variable declared before it (the fixtures cover the Todo
// errors for a loop variable that is a context variable). The other
// cases report nothing, except one immutability message; the per-pass test
// compares the function that codegen builds for them with the one the
// build of the compiler records: loops, labels, switch, try, object
// methods, optional chains, method calls, JSX attribute strings that need
// an expression container, JSX namespaced and member tags, fragments,
// template literals, regular expressions, import.meta, update expressions,
// deletes, spreads, TypeScript casts, early returns, the cache reset of
// enableResetCacheOnSourceFileChanges and named anonymous functions.
// extract-react-compiler-cases.js lints each case with all compiler rules
// on; the expected messages are what it records, not the lists below.
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

new RuleTester().run('invariant', plugin.default.rules['invariant'], {
	valid: [
		{
			name: 'loops of every kind with breaks, continues and labels',
			code: `function Component(props) {
	const out = [];
	outer: for (let i = 0; i < props.n; i++) {
		for (const x of props.items) {
			if (x === i) continue outer;
			if (x > i) break;
			out.push(x);
		}
	}
	for (const k in props.obj) {
		out.push(k);
	}
	for (const [a, b] of props.pairs) {
		out.push(a + b);
	}
	let j = 0;
	while (j < props.n) {
		j++;
	}
	do {
		j--;
	} while (j > 0);
	block: {
		if (props.stop) break block;
		out.push(j);
	}
	return <div>{out}</div>;
}`,
		},
		{
			name: 'switch and try statements',
			code: `function Component(props) {
	let label;
	switch (props.kind) {
		case 'a':
			label = 'A';
			break;
		case 'b': {
			label = 'B';
			break;
		}
		default:
			label = null;
	}
	let value;
	try {
		value = parse(props.text);
	} catch (e) {
		value = e.message;
	}
	return <div label={label}>{value}</div>;
}`,
		},
		{
			name: 'object methods, getters of values and function expressions',
			code: `function Component(props) {
	const obj = {
		name: props.name,
		greet() {
			return 'hi ' + this.name;
		},
		async load() {
			return await fetchData(props.id);
		},
		['key' + props.k]: props.v,
		1: 'one',
		'quoted-key': 2,
	};
	const f = function named(a) {
		return a + props.offset;
	};
	const g = (a, ...rest) => a + rest.length;
	const h = async () => {
		await props.task;
	};
	return <div obj={obj} f={f} g={g} h={h} />;
}`,
		},
		{
			name: 'optional chains, method calls and new expressions',
			code: `function Component(props) {
	const a = props.user?.profile?.name;
	const b = props.list?.map(x => x * 2);
	const c = props.callback?.(props.value);
	const d = new Map(props.entries);
	const e = props.items.filter(Boolean).join(', ');
	const f = props.obj?.[props.key];
	return <div a={a} b={b} c={c} d={d} e={e} f={f} />;
}`,
		},
		{
			name: 'JSX tags, attributes and children of every kind',
			code: `import * as UI from 'ui';
function Component(props) {
	const quoted = 'say "hi"';
	return (
		<>
			<UI.Panel.Header title="café" quote={quoted} newline={'a\\nb'} {...props.rest}>
				text with &amp; entity {'{braces}'}
				<svg:circle xlink:href="#a" />
				{props.children}
			</UI.Panel.Header>
			<input disabled value={props.value} />
		</>
	);
}`,
		},
		{
			name: 'template literals, tagged templates, regular expressions and import.meta',
			code: `function Component(props) {
	const s = \`hello \${props.name}, you are \${props.age}\`;
	const q = gql\`query { field }\`;
	const r = /ab+c/gi;
	const url = import.meta.url;
	return <div s={s} q={q} r={r} url={url} />;
}`,
		},
		{
			name: 'updates, deletes, computed stores and spreads',
			code: `function Component(props) {
	let count = props.start;
	count++;
	--count;
	const obj = {...props.base};
	obj[props.key] = props.value;
	obj.extra = true;
	delete obj.removed;
	delete obj[props.other];
	const arr = [1, , ...props.more];
	const sum = Math.max(...arr);
	const neg = -1;
	return <div count={count} obj={obj} sum={sum} neg={neg} flag={!props.flag} kind={typeof props.x} />;
}`,
		},
		{
			name: 'an early return inside a memoized scope',
			code: `function Component(props) {
	const items = [];
	if (props.empty) {
		return null;
	}
	for (const x of props.list) {
		items.push(<li key={x}>{x}</li>);
	}
	if (items.length === 0) {
		return <span>none</span>;
	}
	return <ul>{items}</ul>;
}`,
		},
		{
			name: 'destructuring with defaults, holes and rest elements',
			code: `function Component({a, b = 2, ...rest}) {
	const [x, , y = 3, ...others] = useValues(a);
	const {p: {q}, r: renamed = 'r'} = rest;
	let m, n;
	[m, n] = [n, m];
	return <div x={x} y={y} others={others} q={q} renamed={renamed} m={m} n={n} b={b} />;
}`,
		},
		{
			name: 'logical, conditional and sequence expressions',
			code: `function Component(props) {
	const a = props.x ?? props.y;
	const b = props.x || (props.y && props.z);
	const c = props.flag ? props.on : props.off;
	let d = 0;
	const e = (d += 1, d * 2);
	return <div a={a} b={b} c={c} e={e} />;
}`,
		},
		{
			name: 'a debugger statement and a reassigned variable captured by a callback',
			code: `function Component(props) {
	let value = props.initial;
	debugger;
	const update = () => {
		value = props.next;
	};
	useEffect(update);
	return <div>{value}</div>;
}`,
		},
		{
			name: 'enableResetCacheOnSourceFileChanges resets the cache when the source changes',
			code: `function Component(props) {
	const value = [props.a];
	return <div>{value}</div>;
}`,
			options: [{environment: {enableResetCacheOnSourceFileChanges: true}}],
		},
		{
			name: 'enableNameAnonymousFunctions names the anonymous callbacks',
			code: `function Component(props) {
	const onClick = () => props.onSelect(props.id);
	const items = props.list.map(function (x) {
		return x + 1;
	});
	return <button onClick={onClick}>{items}</button>;
}`,
			options: [{environment: {enableNameAnonymousFunctions: true}}],
		},
		{
			name: 'an outlined callback and two components in one file',
			code: `function Component(props) {
	const sorted = props.list.toSorted((a, b) => a - b);
	return <div>{sorted}</div>;
}
function Other(props) {
	const sorted = props.list.toSorted((a, b) => b - a);
	return <div>{sorted}</div>;
}`,
		},
		{
			name: 'TypeScript as, satisfies and non-null expressions',
			filename: 'casts.tsx',
			code: `function Component(props: {value: unknown; items?: number[]}) {
	const v = props.value as string;
	const w = {a: 1} satisfies Record<string, number>;
	const n = props.items!.length;
	return <div v={v} w={w} n={n} />;
}`,
		},
	],
	invalid: [
		{
			name: 'a for statement without an init',
			code: `function Component(props) {
	let i = 0;
	const x = [];
	for (; i < props.n; i += 1) {
		x.push(i);
	}
	return <div x={x} />;
}`,
			errors: [{message: /Expected a variable declaration/}],
		},
		{
			name: 'a for statement whose init is an assignment',
			code: `function Component(props) {
	let i;
	const x = [];
	for (i = 0; i < props.n; i += 1) {
		x.push(i);
	}
	return <div x={x} />;
}`,
			errors: [{message: /Expected a variable declaration/}],
		},
		{
			name: 'a for..in loop that assigns a variable declared before it',
			code: `function Component(props) {
	let key;
	const keys = [];
	for (key in props.obj) {
		keys.push(() => key);
	}
	return <div>{keys.length}</div>;
}`,
			errors: [{message: /Destructure should never be Reassign/}],
		},
		{
			name: 'a for..of loop that assigns a variable declared before it',
			code: `function Component(props) {
	let item;
	const items = [];
	for (item of props.list) {
		items.push(() => item);
	}
	return <div>{items.length}</div>;
}`,
			errors: [{message: /Unexpected Reassign variable in for..of collection/}],
		},
	],
});

