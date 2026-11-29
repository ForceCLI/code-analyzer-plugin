export class Service {
    #cache = new Map<string, number>();
    lookup(key: string): number | undefined {
        const label = `key ${key} has ${this.#cache.get(key)?.toFixed(2) ?? 'none'}`;
        console.log(label);
        return this.#cache.get(key);
    }
    lookup2(key: string): number | undefined {
        const label = `key ${key} has ${this.#cache.get(key)?.toFixed(2) ?? 'none'}`;
        console.log(label);
        return this.#cache.get(key);
    }
}
