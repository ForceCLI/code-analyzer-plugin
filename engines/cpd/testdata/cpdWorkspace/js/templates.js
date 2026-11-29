export function render(name, items) {
    const header = `Hello ${name}, you have ${items.length} items`;
    const nested = `outer ${items.map((i) => `inner ${i}`).join(',')} done`;
    let count = 0x1F + 1_000 + 10n;
    count = count ?? 0;
    return header + nested + count;
}
export function render2(name, items) {
    const header = `Hello ${name}, you have ${items.length} items`;
    const nested = `outer ${items.map((i) => `inner ${i}`).join(',')} done`;
    let count = 0x1F + 1_000 + 10n;
    count = count ?? 0;
    return header + nested + count;
}
