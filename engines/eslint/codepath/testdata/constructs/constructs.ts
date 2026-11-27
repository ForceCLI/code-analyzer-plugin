enum E { A = 1, B = A << 1 }
namespace N { export const x = a ?? b; }
function f(this: Foo, a?: number): asserts a is number { if (!a) throw new Error(); }
abstract class C<T> { abstract m(): void; private x: T = null!; constructor(public y: number = 1) { } }
const v = <T,>(x: T) => x as unknown satisfies T;
type T1 = { [K in keyof X]?: X[K] extends string ? 1 : 2 };
declare module "m" { function g(): void; }
try { a(); } catch (e: unknown) { if (e instanceof Error) throw e; }
label: while (x!) { if (y) continue label; }
