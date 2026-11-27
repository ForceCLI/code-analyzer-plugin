import { LightningElement, api, track } from 'lwc';

export default class MyCmp extends LightningElement {
    @api recordId;
    @api
    get label() {
        return this._label;
    }
    set label(v) {
        this._label = v;
    }
    @api focus() {}
    @track items = [];

    connectedCallback() {
        this.recordId = '001';
        this.label = 'x';
        this.focus = null;
        this.items = [1];
        this.template.querySelector('div').innerHTML = '<b>x</b>';
        document.querySelector('.foo');
        window.document.getElementById('bar');
        this.template.querySelector('p')['outerHTML'] = '';
        const el = this.template.querySelector('span');
        el.insertAdjacentHTML('beforeend', '<i>');
        function inner() {
            this.recordId = 2;
        }
        inner();
        debugger;
    }
}
