import { LightningElement } from 'lwc';

export default class Widget extends LightningElement {
    renderedCallback() {
        let unused = 1;
        var total = 0;
        if (total) { total++; }
        this.template.querySelector('div').innerHTML = '<b>x</b>';
        setTimeout(() => { alert('done'); }, 10);
        console.log(undefinedName, total);
        debugger;
    }

    helper(a, b, c) {
        const thing = new widgetFactory();
        return a + b + c + thing;
    }
}
