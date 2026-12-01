// Cases written for this port: the diagnostics of ValidateNoJSXInTryStatement
// (error-boundaries) and ValidateStaticComponents (static-components), phase
// 7 of CHECKLIST.md, which the compiler's fixtures exercise in few ways.
// extract-react-compiler-cases.js lints each case with all compiler rules
// on; the expected messages are what it records, not the lists below.
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

new RuleTester().run('error-boundaries', plugin.default.rules['error-boundaries'], {
	valid: [
		{
			name: 'jsx after a try statement',
			code: `function Component(props) {
	let value;
	try {
		value = compute(props.value);
	} catch {
		value = null;
	}
	return <div>{value}</div>;
}`,
		},
		{
			name: 'jsx in the catch block of a try statement that is not nested',
			code: `function Component(props) {
	let el;
	try {
		el = render(props.value);
	} catch (e) {
		el = <Fallback error={e} />;
	}
	return el;
}`,
		},
		{
			name: 'jsx in a try block of a callback defined during render',
			code: `function Component(props) {
	const renderItem = (item) => {
		try {
			return <Item item={item} />;
		} catch {
			return null;
		}
	};
	return <List items={props.items} renderItem={renderItem} />;
}`,
		},
	],
	invalid: [
		{
			name: 'a jsx fragment and an element in a try block',
			code: `function Component(props) {
	let el;
	try {
		const header = <Header />;
		el = <>{header}{props.children}</>;
	} catch {
		el = null;
	}
	return el;
}`,
			errors: 2,
		},
		{
			name: 'jsx in a catch block nested in an outer try block',
			code: `function Component(props) {
	let el;
	try {
		try {
			el = render(props.value);
		} catch {
			el = <Fallback />;
		}
	} catch {
		el = null;
	}
	return el;
}`,
			errors: 1,
		},
		{
			name: 'jsx in a loop and a conditional inside a try block',
			code: `function Component(props) {
	const items = [];
	try {
		for (const item of props.items) {
			if (item.visible) {
				items.push(<Item key={item.id} item={item} />);
			}
		}
	} catch {
		return null;
	}
	return items;
}`,
			errors: 1,
		},
		{
			name: 'jsx in a try block of a hook',
			code: `function useElement(value) {
	let el = null;
	try {
		el = <span>{value}</span>;
	} catch {}
	return el;
}`,
			errors: 1,
		},
		{
			name: 'jsx in a try block of a TypeScript component',
			filename: 'Component.tsx',
			code: `function Component(props: {value: string}) {
	let el: JSX.Element | null = null;
	try {
		el = <div>{props.value}</div>;
	} catch {
		el = null;
	}
	return el;
}`,
			errors: 1,
		},
	],
});

new RuleTester().run('static-components', plugin.default.rules['static-components'], {
	valid: [
		{
			name: 'a component read from props',
			code: `function Component(props) {
	const Inner = props.component;
	return <Inner />;
}`,
		},
		{
			name: 'a member of a component created during render',
			code: `function Component(props) {
	const Lib = createLibrary(props.kind);
	return <Lib.Item />;
}`,
		},
		{
			name: 'a component created in a callback and not rendered during render',
			code: `function Component(props) {
	const onClick = () => {
		const Inner = createComponent(props.kind);
		show(<Inner />);
	};
	return <button onClick={onClick} />;
}`,
		},
	],
	invalid: [
		{
			name: 'a component chosen by a condition between a created and an imported one',
			code: `import Default from './Default';
function Component(props) {
	let Inner;
	if (props.custom) {
		Inner = createComponent(props.kind);
	} else {
		Inner = Default;
	}
	return <Inner />;
}`,
			errors: 1,
		},
		{
			name: 'a component created during render and rendered twice',
			code: `function Component(props) {
	const Inner = makeComponent();
	return (
		<div>
			<Inner />
			<Inner value={props.value} />
		</div>
	);
}`,
			errors: 2,
		},
		{
			name: 'a component declared as a function during render',
			code: `function Component(props) {
	function Inner() {
		return <div>{props.value}</div>;
	}
	return <Inner />;
}`,
			errors: 1,
		},
		{
			name: 'a component returned by a method call during render',
			code: `function Component(props) {
	const Lazy = React.lazy(() => import(props.path));
	return <Lazy />;
}`,
			errors: 1,
		},
		{
			name: 'a component created by a hook-like call during render',
			code: `function Component(props) {
	const Styled = useStyled(props.theme);
	return <Styled />;
}`,
			errors: 1,
		},
		{
			name: 'a component copied to another variable before it is rendered',
			code: `function Component(props) {
	const Created = createComponent(props.kind);
	const Alias = Created;
	return <Alias />;
}`,
			errors: 1,
		},
	],
});
