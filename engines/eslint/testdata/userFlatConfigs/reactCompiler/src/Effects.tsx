import {useEffect, useMemo, useRef, useState} from 'react';
import {useForm} from 'react-hook-form';

export function RefInEffect(props: {a: number}) {
	const ref = useRef();
	useEffect(() => {}, [ref.current]);
}

export function Derived({first, last}: {first: string; last: string}) {
	const [fullName, setFullName] = useState('');
	useEffect(() => {
		setFullName(first + ' ' + last);
	}, [first, last]);
	return <div>{fullName}</div>;
}

export function ReassignInMemo() {
	let x;
	const y = useMemo(() => {
		let z;
		x = [];
		z = true;
		return z;
	}, []);
	return [x, y];
}

export function Dependencies(props: {a: number; b: {c: string}}) {
	const [count, setCount] = useState(0);
	useEffect(() => {
		log(props.a, props.b.c, count);
	}, [props.b.c, props.x, count]);
	return <div>{count}</div>;
}

export function Form() {
	const form = useForm();
	const name = form.watch('name');
	return <div>{name}</div>;
}
