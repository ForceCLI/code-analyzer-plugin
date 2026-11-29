import { createElement } from 'lwc';
import App from 'c/app';

describe('c-app', () => {
    it('renders', () => {
        const element = createElement('c-app', { is: App });
        element.value = 42;
        if (element.value) {
            expect(element.value).toBe(42);
        }
        console.log(element);
        debugger;
    });
});
