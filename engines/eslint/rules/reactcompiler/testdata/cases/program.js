// Cases written for this port: the entry point (Entrypoint/Program.ts,
// Suppression.ts and Imports.ts, phase 11 of CHECKLIST.md) with the plugin
// options that a rule option can set: compilationMode, panicThreshold,
// gating, dynamicGating, sources, customOptOutDirectives,
// eslintSuppressionRules, flowSuppressions, ignoreUseNoForget, target,
// logger, outputMode and noEmit, and the environment options that raise
// Config errors. extract-react-compiler-cases.js lints each case with all
// compiler rules on and the case's options; the expected messages (or the
// error ESLint throws) are what it records, not what the names below say.
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

// Two components, each with an immutability error, and a hook with a
// hooks error.
const twoComponents = `function First(props) {
	props.x = 1;
	return <div />;
}
function Second(props) {
	props.y = 2;
	return <div />;
}
function useThing(cond) {
	if (cond) {
		useState(0);
	}
	return 1;
}`;

const annotated = `function First(props) {
	'use memo';
	props.x = 1;
	return <div />;
}
function Second(props) {
	props.y = 2;
	return <div />;
}
function plain(props) {
	'use memo';
	props.z = 3;
	return 1;
}`;

const topLevelPlain = `function plain(props) {
	props.x = 1;
	function Inner(p) {
		p.y = 2;
		return <div />;
	}
	return Inner;
}
const arrow = (props) => {
	props.w = 4;
};`;

const suppressed = `function First(props) {
	// eslint-disable-next-line my-rule
	props.x = 1;
	return <div />;
}
/* eslint-disable my-rule */
function Second(props) {
	props.y = 2;
	return <div />;
}
/* eslint-enable my-rule */
function Third(props) {
	props.z = 3;
	return <div />;
}`;

const flowSuppressed = `function First(props) {
	// $FlowFixMe[react-rule-hook]
	props.x = 1;
	return <div />;
}
function Second(props) {
	// $FlowFixMe[react-rule-unsafe-ref]
	props.y = 2;
	return <div />;
}
function Third(props) {
	// $FlowFixMe[incompatible-type]
	props.z = 3;
	return <div />;
}`;

const optedOut = `function First(props) {
	'use no memo';
	props.x = 1;
	return <div />;
}
function Second(props) {
	'use no forget';
	props.y = 2;
	return <div />;
}
function Third(props) {
	'use bogus';
	props.z = 3;
	return <div />;
}`;

const dynamicGating = `function First(props) {
	'use memo if(isEnabled)';
	props.x = 1;
	return <div />;
}
function Second(props) {
	'use memo if(a.b)';
	props.y = 2;
	return <div />;
}
function Third(props) {
	'use memo if(one)';
	'use memo if(two)';
	props.z = 3;
	return <div />;
}
function Fourth(props) {
	props.w = 4;
	return <div />;
}`;

const importsAndComponent = `import {useFoo} from 'some-module';
import {c as useMemoCache} from 'react-compiler-runtime';
function Component(props) {
	const x = useFoo();
	props.x = x;
	return <div />;
}
function Other(props) {
	props.y = 1;
	return <div />;
}`;

const outlined = `function Component(props) {
	const onClick = () => console.log('click');
	const items = props.items.map((item) => <Item key={item.id} item={item} onClick={onClick} />);
	props.x = 1;
	return <ul>{items}</ul>;
}
export function Item({item, onClick}) {
	const [state, setState] = useState(0);
	useEffect(() => {
		setState(item.count);
	}, [item]);
	return <li onClick={onClick} ref={null}>{state}</li>;
}
const Arrow = ({items}) => {
	const rendered = items.map((item) => <span key={item}>{item}</span>);
	items.length = 0;
	return <div>{rendered}</div>;
};
function Last(props) {
	props.z = 3;
	return <div />;
}`;

const ssr = `function Component({initial, items}) {
	const [count, setCount] = useState(0);
	const [label] = useState('label');
	const [list] = useState([]);
	const [state, dispatch] = useReducer(reducer, initial);
	const [other] = useReducer(reducer, initial, init);
	const ref = useRef(null);
	useEffect(() => {
		setCount(count + 1);
	});
	useLayoutEffect(() => {});
	const handler = useEffectEvent(() => setCount(1));
	const onClick = () => setCount(2);
	items.push(count);
	return (
		<div onClick={onClick} ref={ref} className="c" data-x={label} {...props}>
			<my-element onClick={onClick} ref={ref} />
			{state}
			{other}
			{list}
			{ref.current}
		</div>
	);
}`;

// Components without errors, which the client and ssr output modes
// compile and whose outlined functions they put into the program: after a
// function declaration (in the program, in an export, in a function's
// body) or at the end of the program.
const compiledWithOutlined = `function Component(props) {
	const onClick = () => console.log('click');
	const items = props.items.map((item) => <Item key={item.id} item={item} />);
	return <ul onClick={onClick}>{items}</ul>;
}
export function Item({item}) {
	const format = (x) => x.toFixed(2);
	return <li>{format(item.price)}</li>;
}
const Arrow = ({items}) => {
	const rendered = items.map((item) => <span key={item}>{item}</span>);
	return <div>{rendered}</div>;
};
export default function Last({a}) {
	const f = () => 1;
	return <div onClick={f}>{a}</div>;
}
function outer() {
	function Nested({x}) {
		const g = () => 2;
		return <b onClick={g}>{x}</b>;
	}
	return Nested;
}
function After(props) {
	const h = () => 3;
	props.x = h;
	return <i onClick={h} />;
}`;

// JSX that JSX outlining moves into a component of its own (from the
// compiler's jsx-outlining-simple.js fixture), which the client and ssr
// output modes then compile as a component, and a component after it.
const jsxOutlined = `function Component({arr}) {
	const x = useX();
	return (
		<>
			{arr.map((i, id) => {
				return (
					<Bar key={id} x={x}>
						<Baz i={i}></Baz>
						<Foo i={i}></Foo>
					</Bar>
				);
			})}
		</>
	);
}
const Arrow = ({arr}) => {
	return arr.map((i) => (
		<Bar key={i}>
			<Baz i={i} />
			<Foo i={i} />
		</Bar>
	));
};
function Later(props) {
	props.x = 1;
	return <div />;
}`;

const ruleTester = new RuleTester();
ruleTester.run('entry point', plugin.default.rules['immutability'], {
	valid: [
		{name: 'two components and a hook, default options', code: twoComponents},
		{name: 'compilationMode annotation', code: annotated, options: [{compilationMode: 'annotation'}]},
		{name: 'compilationMode syntax', code: twoComponents, options: [{compilationMode: 'syntax'}]},
		{name: 'compilationMode all', code: topLevelPlain, options: [{compilationMode: 'all'}]},
		{name: 'compilationMode all in upper case', code: topLevelPlain, options: [{compilationMode: 'ALL'}]},
		{name: 'compilationMode infer on plain functions', code: topLevelPlain, options: [{compilationMode: 'infer'}]},
		{name: 'an unknown compilationMode', code: twoComponents, options: [{compilationMode: 'bogus'}]},
		{name: 'panicThreshold all_errors', code: twoComponents, options: [{panicThreshold: 'all_errors'}]},
		{name: 'panicThreshold critical_errors', code: twoComponents, options: [{panicThreshold: 'critical_errors'}]},
		{
			name: 'eslintSuppressionRules without hook validation',
			code: suppressed,
			options: [{eslintSuppressionRules: ['my-rule'], environment: {validateHooksUsage: false}}],
		},
		{
			name: 'eslintSuppressionRules with hook and memo dependency validation is ignored',
			code: suppressed,
			options: [{eslintSuppressionRules: ['my-rule']}],
		},
		{
			name: 'eslintSuppressionRules as an empty string',
			code: suppressed,
			options: [{eslintSuppressionRules: '', environment: {validateHooksUsage: false}}],
		},
		{
			name: 'eslintSuppressionRules as a number',
			code: suppressed,
			options: [{eslintSuppressionRules: 5, environment: {validateHooksUsage: false}}],
		},
		{
			name: 'the default eslint suppressions without memo dependency validation',
			code: suppressed.replaceAll('my-rule', 'react-hooks/rules-of-hooks'),
			options: [{environment: {validateExhaustiveMemoizationDependencies: false}}],
		},
		{name: 'flowSuppressions', code: flowSuppressed, options: [{flowSuppressions: true}]},
		{name: 'Flow suppressions of the rules without flowSuppressions', code: flowSuppressed},
		{name: 'opt-out directives', code: optedOut},
		{name: 'opt-out directives with ignoreUseNoForget', code: optedOut, options: [{ignoreUseNoForget: true}]},
		{
			name: 'customOptOutDirectives',
			code: optedOut,
			options: [{customOptOutDirectives: ['use bogus']}],
		},
		{name: 'an invalid customOptOutDirectives', code: optedOut, options: [{customOptOutDirectives: 'use bogus'}]},
		{name: 'a module-scope opt-out', code: `'use no memo';\n` + twoComponents},
		{name: 'a module-scope opt-out in client mode', code: `'use no memo';\n` + twoComponents, options: [{outputMode: 'client'}]},
		{name: 'dynamic gating directives without the option', code: dynamicGating},
		{name: 'dynamicGating', code: dynamicGating, options: [{dynamicGating: {source: 'flags'}}]},
		{
			name: 'dynamicGating in annotation mode',
			code: dynamicGating,
			options: [{dynamicGating: {source: 'flags'}, compilationMode: 'annotation'}],
		},
		{
			name: 'dynamicGating with panicThreshold all_errors',
			code: dynamicGating,
			options: [{dynamicGating: {source: 'flags'}, panicThreshold: 'all_errors'}],
		},
		{name: 'an invalid dynamicGating', code: dynamicGating, options: [{dynamicGating: {module: 'flags'}}]},
		{name: 'gating', code: twoComponents, options: [{gating: {source: 'flags', importSpecifierName: 'isOn'}}]},
		{
			name: 'gating in client mode',
			code: twoComponents,
			options: [{gating: {source: 'flags', importSpecifierName: 'isOn'}, outputMode: 'client'}],
		},
		{name: 'an invalid gating', code: twoComponents, options: [{gating: {source: 'flags'}}]},
		{name: 'sources that include the file', code: twoComponents, options: [{sources: ['/project/']}]},
		{name: 'sources that exclude the file', code: twoComponents, options: [{sources: ['/other/']}]},
		{name: 'sources as a string', code: twoComponents, options: [{sources: 'pro'}]},
		{name: 'target 18 with an import of its runtime', code: importsAndComponent, options: [{target: '18'}]},
		{name: 'target 19 with an import of another runtime', code: importsAndComponent, options: [{target: '19'}]},
		{
			name: 'a meta-internal target',
			code: importsAndComponent,
			options: [{target: {kind: 'donotuse_meta_internal', runtimeModule: 'some-module'}}],
		},
		{name: 'an invalid target', code: twoComponents, options: [{target: '20'}]},
		{name: 'a logger option', code: twoComponents, options: [{logger: {}}]},
		{name: 'a null logger option', code: twoComponents, options: [{logger: null}]},
		{
			name: 'a moduleTypeProvider that is not a function',
			code: importsAndComponent,
			options: [{environment: {moduleTypeProvider: 'x'}}],
		},
		{
			name: 'a moduleTypeProvider that is not a function with panicThreshold none',
			code: importsAndComponent,
			options: [{panicThreshold: 'none', environment: {moduleTypeProvider: 'x'}}],
		},
		{name: 'an invalid environment', code: twoComponents, options: [{environment: {validateHooksUsage: 'yes'}}]},
		{name: 'an unknown plugin option', code: twoComponents, options: [{unknownOption: true}]},
		{name: 'outputMode client', code: outlined, options: [{outputMode: 'client'}]},
		{name: 'outputMode client with JSX outlining', code: outlined, options: [{outputMode: 'client', environment: {enableJsxOutlining: true}}]},
		{name: 'outputMode lint with JSX outlining', code: outlined, options: [{environment: {enableJsxOutlining: true}}]},
		{name: 'outputMode client in annotation mode', code: annotated, options: [{outputMode: 'client', compilationMode: 'annotation'}]},
		{name: 'outputMode ssr', code: ssr, options: [{outputMode: 'ssr'}]},
		{name: 'outputMode ssr on two components', code: twoComponents, options: [{outputMode: 'ssr'}]},
		{name: 'outputMode lint on the ssr case', code: ssr},
		{name: 'an unknown outputMode', code: twoComponents, options: [{outputMode: 'bogus'}]},
		{name: 'noEmit without outputMode', code: outlined, options: [{outputMode: null, noEmit: true}]},
		{name: 'neither noEmit nor outputMode', code: outlined, options: [{outputMode: null}]},
		{name: 'outlined functions in client mode', code: compiledWithOutlined, options: [{outputMode: 'client'}]},
		{
			name: 'outlined functions and JSX in client mode',
			code: compiledWithOutlined,
			options: [{outputMode: 'client', environment: {enableJsxOutlining: true}}],
		},
		{name: 'outlined functions in ssr mode', code: compiledWithOutlined, options: [{outputMode: 'ssr'}]},
		{name: 'outlined functions in lint mode', code: compiledWithOutlined},
		{
			name: 'outlined functions and JSX in a TypeScript file in client mode',
			filename: 'test.tsx',
			code: compiledWithOutlined,
			options: [{outputMode: 'client', environment: {enableJsxOutlining: true}}],
		},
		{
			name: 'outlined JSX in client mode',
			code: jsxOutlined,
			options: [{outputMode: 'client', environment: {enableJsxOutlining: true}}],
		},
		{
			name: 'outlined JSX in ssr mode',
			code: jsxOutlined,
			options: [{outputMode: 'ssr', environment: {enableJsxOutlining: true}}],
		},
		{name: 'outlined JSX in lint mode', code: jsxOutlined, options: [{environment: {enableJsxOutlining: true}}]},
		{name: 'a TypeScript file in client mode', filename: 'test.tsx', code: outlined, options: [{outputMode: 'client'}]},
	],
	invalid: [],
});
