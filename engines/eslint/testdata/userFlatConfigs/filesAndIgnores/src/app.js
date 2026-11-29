import { LightningElement, api } from 'lwc';

export default class App extends LightningElement {
    @api value;

    connectedCallback() {
        var count = 2;
        if (this.value == null) {
            console.log(count * 60);
        }
        if (this.value == 'x') {
            this.value = 3;
        }
        debugger;
    }
}
