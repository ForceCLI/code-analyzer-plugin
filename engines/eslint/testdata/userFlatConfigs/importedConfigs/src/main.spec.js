describe('main', () => {
    it('works', () => {
        const options = { alpha: 1, beta: 2 };
        expect(options.alpha + 7).toBe(8);
        jasmine.any(Number);
    });
});
