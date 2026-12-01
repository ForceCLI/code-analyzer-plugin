// @rename 2 x y
function Component(props) {
	const x = 0;
	{
		const x = 1;
		let y = x;
	}
	if (props.a) {
		let x = 2;
		x++;
	}
	return x;
}
