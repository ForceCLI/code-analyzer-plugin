// Cases written for this port, recorded with the installed plugin
// (generate/extract-slds-rule-cases.js). The names of the cases whose
// upstream result the port does not reproduce start with "bug:"; see
// ../differences.json.
module.exports = {
	rule: 'enforce-bem-usage',
	language: 'html',
	valid: [],
	invalid: [
		{name: 'one class', code: '<div class="slds-box--small"></div>'},
		{name: 'several classes', code: '<template>\n  <div class="slds-text-longform slds-box--small slds-p-right--xxx-small"></div>\n</template>'},
		{name: 'bug: class names that are Object.prototype properties', code: '<div class="toString constructor slds-box--small"></div>'},
		{name: 'bug: white space around the equals sign', code: '<div class = "slds-box--small"></div>'},
		{name: 'bug: a class on a later line of the value', code: '<div class="slds-text-longform\n    slds-box--small"></div>'},
		{name: 'bug: a class that is part of an earlier class', code: '<div class="slds-box--small-x slds-box--small"></div>'},
		{name: 'bug: a class that occurs twice', code: '<div class="slds-box--small slds-box--small"></div>'},
	],
};
