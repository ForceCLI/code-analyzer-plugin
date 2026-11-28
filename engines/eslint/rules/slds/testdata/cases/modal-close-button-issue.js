// Cases written for this port; see enforce-bem-usage.js.
module.exports = {
	rule: 'modal-close-button-issue',
	language: 'html',
	valid: [],
	invalid: [
		{name: 'bug: the Aura lightning:buttonIcon component', filename: 'test.cmp', code: '<aura:component>\n  <lightning:buttonIcon class="slds-modal__close slds-button_icon-inverse" variant="bare-inverse" iconName="utility:close"/>\n</aura:component>'},
		{name: 'bug: a class that contains slds-modal__close', code: '<lightning-button-icon class="slds-modal__close-x" variant="bare-inverse"></lightning-button-icon>'},
		{name: 'the Aura lightning:icon component in a button', filename: 'test.cmp', code: '<button class="slds-button slds-modal__close"><lightning:icon variant="bare-inverse" iconName="utility:close"/></button>'},
	],
};
