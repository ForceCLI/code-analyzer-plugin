import {useMemo, useState} from 'react';
import {identity, Stringify} from 'shared-runtime';

export function Boundary(props) {
	let el;
	try {
		let value;
		try {
			value = identity(props.foo);
		} catch {
			el = <div value={value} />;
		}
	} catch {
		return null;
	}
	return el;
}

export function WithInnerComponent() {
	const Foo = () => {
		someGlobal = true;
	};
	return <Foo />;
}

export function Conditional(props) {
	if (props.cond) {
		useState(0);
	}
	props.count = 1;
	return <div />;
}

export function Reassigned(props) {
	let Component = Stringify;
	Component = useMemo(() => {
		return Component;
	}, [Component]);
	return <Component {...props} />;
}

export function Gated(props) {
	'use memo if(a.b)';
	return <div>{props.x}</div>;
}

export function Suppressed(props) {
	// eslint-disable-next-line react-hooks/rules-of-hooks
	const value = props.cond ? useState(0) : null;
	return <div>{value}</div>;
}
