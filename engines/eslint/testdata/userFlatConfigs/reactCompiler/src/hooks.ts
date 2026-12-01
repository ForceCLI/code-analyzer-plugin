import {useEffect, useState} from 'react';
import {useVirtualizer} from '@tanstack/react-virtual';

export function useMirror(value: number, factor: number) {
	const [state, setState] = useState(value);
	useEffect(() => {
		setState(value * factor);
	}, [value, factor]);
	return state;
}

export function useConditional(cond: boolean) {
	if (cond) {
		useState(0);
	}
	const list = useVirtualizer({count: 3});
	return list.getTotalSize();
}

export function useMutate(props: {items: number[]}) {
	props.items.push(1);
	return useState(props.items);
}
