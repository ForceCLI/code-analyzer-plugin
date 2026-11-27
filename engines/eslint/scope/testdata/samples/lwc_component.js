import { LightningElement, api, track, wire } from 'lwc';
import getRecords from '@salesforce/apex/Controller.getRecords';
import LABEL from '@salesforce/label/c.Greeting';
/* global sforce, legacyLib:writable */
/* exported helperName */

const PAGE_SIZE = 10;

export default class RecordList extends LightningElement {
    @api recordId;
    @track records = [];
    @wire(getRecords, { recordId: '$recordId', pageSize: PAGE_SIZE })
    wiredRecords({ error, data }) {
        if (data) {
            this.records = data.map((r, i) => ({ ...r, index: i }));
        } else if (error) {
            this.error = error;
        }
    }
    label = LABEL;
    #count = 0;
    static instances = 0;
    static {
        RecordList.instances = 1;
        var inStatic = this;
    }
    [Symbol.iterator]() { return this.records[Symbol.iterator](); }
    get hasRecords() { return this.records.length > 0 && this.#count >= 0; }
    set count(value) { this.#count = value; }
    handleClick(event) {
        const { target: { dataset: { id } = {} } = {} } = event;
        let [first, , third = PAGE_SIZE, ...rest] = this.records;
        legacyLib = sforce.connection;
        console.log(id, first, third, rest, #count in this);
        this.dispatchEvent(new CustomEvent('select', { detail: id }));
    }
    connectedCallback() {
        super.connectedCallback && super.connectedCallback();
        window.addEventListener('resize', this.handleResize = () => this.render());
    }
}

function helperName() {}
