import def, {named as alias, type T} from "m";
import * as ns from "ns";
import json from "./x.json" with {type: "json"};
import eq = require("eq");
import Q = ns.Q;
export import P = ns.P;
export * from "all";
export * as nsx from "nsx";
export {def, alias as "string name"};
export default class Base<T> implements I<T> {
	static #count = 0;
	#v: T;
	get #value(): T { return this.#v; }
	set #value(v: T) { this.#v = v; }
	static async *#gen() {}
	constructor(public readonly x: number, protected y?: string) {}
	m(this: Base<T>, ...rest: number[]): asserts this is Base<T> {}
	declare z: number;
	[key: string]: any;
}
export const enum CE { A = 1 << 0, B = A | 2 }
declare global { interface Window { x: number } }
declare module "mod" { export function f(): void; }
namespace A.B.C { export const v = 1; }
export type { T as U };
export abstract class Abs { abstract get g(): number; protected abstract m?(): void; }
let x: typeof import("m", { with: { "resolution-mode": "import" } });
let o = { async *[Symbol.iterator]() {}, get a() { return 1; }, set a(v) {}, "q": 1, 2: 3, [4]: 5 };
label: for (;;) { continue label; }
using res = open();
for await (const x of y) {}
await Promise.resolve();
