// Cases written for this port; see enforce-bem-usage.js.
module.exports = {
	rule: 'no-deprecated-classes-slds2',
	language: 'html',
	valid: [],
	invalid: [
		{name: 'a deprecated class', code: '<div class="slds-action-overflow_touch"></div>'},
		{name: 'bug: white space around the equals sign', code: '<div class = "slds-action-overflow_touch"></div>'},
		{name: 'bug: a class on a later line of the value', code: '<div class="slds-box\n    slds-action-overflow_touch"></div>'},
		{name: 'bug: a class that is part of an earlier class', code: '<div class="slds-action-overflow_touch_x slds-action-overflow_touch"></div>'},
	],
};
