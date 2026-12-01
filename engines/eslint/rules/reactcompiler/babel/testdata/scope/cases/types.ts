// @rename 1 value v2
import type {T} from './t';
import {type U, V} from './u';
type Alias<X> = {x: X};
interface I { m(): void }
enum E { A, B = A }
namespace NS { export const z = 1; }
declare const declared: number;
function f(value: Alias<T>, other?: U): value is V {
	const cast = value as unknown as V;
	const sat = other satisfies U | undefined;
	return !!cast && !!sat && E.A === 0;
}
abstract class Base<P> extends Object implements I { constructor(private readonly p: P, public q = 1) { super(); } abstract a(): void; m() {} }
let nn = f!(null as any, undefined)!;
export = f;
