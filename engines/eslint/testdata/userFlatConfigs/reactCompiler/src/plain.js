import {useMemo, useState} from 'react';

export const YearsAndMonthsSince = () => {
	const diff = foo();
	const months = Math.floor(diff.bar());
	return <>{months}</>;
};

export function Memo({item, cond}) {
	const [prevItem, setPrevItem] = useState(item);
	const [state, setState] = useState(0);

	useMemo(() => {
		if (cond) {
			setPrevItem(item);
			setState(0);
		}
	}, [cond, key, init]);

	return state;
}

export function Impure() {
	const date = Date.now();
	const now = performance.now();
	const rand = Math.random();
	return <Foo date={date} now={now} rand={rand} />;
}

let renderCount = 0;

export function NoHooks() {
	renderCount++;
	return <div />;
}

export function Evaluated(props) {
	eval('props.x = true');
	return <div />;
}

export function Capitalized(props) {
	const x = SomeFunction(props.a);
	return <div>{x}</div>;
}
