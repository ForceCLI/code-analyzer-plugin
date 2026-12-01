import { LightningElement, wire, api } from 'lwc';
import { getRecord } from 'lightning/uiRecordApi';
import { getContacts } from 'lightning/uiListApi';
import missing from './missing';
import present from './b';

export default class A extends LightningElement {
	@api recordId;
	@wire(getRecord, { recordId: '$recordId', fields: ['Account.Name'] }) record;
	@wire(getContacts, { recordId: '$other' }) contacts;

	load() {
		import('./c');
		import(this.name);
		jest.resetModuleRegistry();
		jest.genMockFromModule('x');
		return [missing, present, new Object(), (function () {})()];
	}
}
