// @rename 1 count n
import * as React from 'react';
export function Counter({initial}: {initial: number}) {
	const [count, setCount] = React.useState<number>(initial);
	const ref = React.useRef<HTMLDivElement>(null);
	return <div ref={ref} onClick={() => setCount(c => c + count)}>{count}</div>;
}
const Generic = <T,>(props: {items: T[]}) => <ul>{props.items.map((item, i) => <li key={i}>{String(item)}</li>)}</ul>;
