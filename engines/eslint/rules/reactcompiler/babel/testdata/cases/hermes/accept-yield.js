function* g() { yield; yield 1; yield* h(); const x = yield; }
