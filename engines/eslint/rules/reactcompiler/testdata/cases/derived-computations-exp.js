// Cases written for this port: ValidateNoDerivedComputationsInEffects_exp
// (phase 7 of CHECKLIST.md), which runs only when the rule option sets
// environment.validateNoDerivedComputationsInEffects_exp, and reports under
// no-deriving-state-in-effects. extract-react-compiler-cases.js lints each
// case with all compiler rules on and the case's options; the expected
// messages are what it records, not the lists below.
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

const options = [{environment: {validateNoDerivedComputationsInEffects_exp: true}}];

new RuleTester().run('no-deriving-state-in-effects', plugin.default.rules['no-deriving-state-in-effects'], {
	valid: [
		{
			name: 'a set state of a value read from a ref',
			options,
			code: `function Component({value}) {
	const ref = useRef(value);
	const [state, setState] = useState(null);
	useEffect(() => {
		const current = ref.current;
		setState(current);
	}, [value]);
	return <div>{state}</div>;
}`,
		},
		{
			name: 'a set state after a call of a global',
			options,
			code: `function Component({value}) {
	const [state, setState] = useState(null);
	useEffect(() => {
		track(value);
		setState(value);
	}, [value]);
	return <div>{state}</div>;
}`,
		},
		{
			name: 'a set state function that is also passed to a child',
			options,
			code: `function Component({value}) {
	const [state, setState] = useState(null);
	useEffect(() => {
		setState(value);
	}, [value]);
	return <Child value={state} onChange={setState} />;
}`,
		},
		{
			name: 'a set state in a loop of the effect',
			options,
			code: `function Component({values}) {
	const [state, setState] = useState(null);
	useEffect(() => {
		for (const value of values) {
			setState(value);
		}
	}, [values]);
	return <div>{state}</div>;
}`,
		},
		{
			name: 'a set state of a value the cleanup function reads',
			options,
			code: `function Component({value}) {
	const [state, setState] = useState(null);
	useEffect(() => {
		const next = value * 2;
		setState(next);
		return () => {
			release(next);
		};
	}, [value]);
	return <div>{state}</div>;
}`,
		},
		{
			name: 'an effect without a dependency array',
			options,
			code: `function Component({value}) {
	const [state, setState] = useState(null);
	useEffect(() => {
		setState(value);
	});
	return <div>{state}</div>;
}`,
		},
	],
	invalid: [
		{
			name: 'a set state of a value derived from two props',
			options,
			code: `function Component({first, last}) {
	const [fullName, setFullName] = useState('');
	useEffect(() => {
		const name = first + ' ' + last;
		setFullName(name);
	}, [first, last]);
	return <div>{fullName}</div>;
}`,
			errors: 1,
		},
		{
			name: 'a set state of a value derived from props and state',
			options,
			code: `function Component({items}) {
	const [filter, setFilter] = useState('');
	const [visible, setVisible] = useState([]);
	useEffect(() => {
		const matching = items.filter((item) => item.name.includes(filter));
		setVisible(matching);
	}, [items, filter]);
	return <List items={visible} filter={filter} onFilter={setFilter} />;
}`,
			errors: 1,
		},
		{
			name: 'a set state of a hook parameter',
			options,
			code: `function useMirror(value, factor) {
	const [state, setState] = useState(value);
	useEffect(() => {
		const scaled = value * factor;
		setState(scaled);
	}, [value, factor]);
	return state;
}`,
			errors: 1,
		},
		{
			name: 'a set state of a value derived through a conditional',
			options,
			code: `function Component(props) {
	const [label, setLabel] = useState('');
	useEffect(() => {
		let next;
		if (props.short) {
			next = props.name.slice(0, 3);
		} else {
			next = props.name;
		}
		setLabel(next);
	}, [props.short, props.name]);
	return <span>{label}</span>;
}`,
			errors: 1,
		},
		{
			name: 'a set state function copied to a local before the call',
			options,
			code: `function Component({value}) {
	const [state, setState] = useState(0);
	const update = setState;
	useEffect(() => {
		update(value + 1);
	}, [value]);
	return <div>{state}</div>;
}`,
			errors: 1,
		},
	],
});
