import React, {useState, useEffect as useE} from 'react';
import * as ns from './ns';
export const exported = 1, other = 2;
export function exportedFn() { return useState(); }
export default class Klass {}
export {ns as namespace};
export * from './star';
const local = useE;
function Component() {
	const [state, setState] = useState(0);
	return <div onClick={() => setState(state + 1)}><Klass.Inner /><local.thing /><span>{ns.value}</span><a:b /></div>;
}
