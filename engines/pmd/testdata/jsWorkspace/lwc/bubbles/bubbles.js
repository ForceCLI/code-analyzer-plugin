import { LightningElement, api, wire } from 'lwc';
import getRecords from '@salesforce/apex/Controller.getRecords';

let count = 0;

export default class Bubbles extends LightningElement {
    @api recordId;
    @wire(getRecords, { recordId: '$recordId', })
    records;
    error;
    bubbles = true;
    composed = true;

    async load() {
        try {
            this.records = await getRecords({ recordId: this.recordId });
            this.error = undefined;
        } catch (error) {
            this.error = error;
        }
        count = count + 1;
        total = count;
        if (this.records) console.log(this.records);
    }

    notify() {
        const detail = { ...this.records, extra: true };
        this.dispatchEvent(new CustomEvent('notify', { bubbles: true, composed: true, detail }));
        this.items?.forEach((item) => {
            if (item = this.next()) {
                return;
            }
        });
    }

    get label() {
        if (this.error) {
            return 'Error';
        } else {
            return 'OK';
        }
    }
}
