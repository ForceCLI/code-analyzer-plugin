import { LightningElement } from 'lwc';

export default class Widget extends LightningElement {
    connectedCallback() {
        alert('hello');
    }
}
