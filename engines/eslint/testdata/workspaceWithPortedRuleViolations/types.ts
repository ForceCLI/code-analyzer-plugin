function f(x: number): number {
    debugger;
    if (x === -0) {
        return 0;
    }
    const o: Record<string, number> = { a: 1, a: 2 };
    if (x == NaN) {}
    try { f(1); } catch {}
    return o.a;
}
export default f;
