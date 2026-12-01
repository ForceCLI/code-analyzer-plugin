const [a, , b = 1, ...c] = d; const {e, f: g = 2, ...h} = i; f(...j); const k = [...l, , m]; function n(o, [p], {q}, ...r) {}
const r1 = ([...a]) => a, r2 = ([b, ...c]) => c, r3 = ([[...d]]) => d, r4 = ([...[e]] = []) => e, r5 = ({f: [...g]}) => g;
