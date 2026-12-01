// Cases for branches of the @salesforce/eslint-plugin-lightning rules that
// the plugin's tests do not cover: computed and private member names,
// optional chains and module sources that are not string literals.
// generate/extract-plugin-rule-cases.js records what the installed plugin
// reports for them in testdata/extra.
'use strict';

module.exports = {
	'no-aura-localization-service': {
		valid: [
			"$A['localizationService']; a['$A'].localizationService; $B.localizationService; $A.localizationServices;",
		],
		invalid: [
			'$A.localizationService; window.$A.localizationService; $A?.localizationService.x; a[$A].localizationService; a.b.$A.localizationService.c();',
			'class C { #$A; #localizationService; m($A) { this.#$A.localizationService; $A.#localizationService; } }',
		],
	},
	'no-moment': {
		valid: [
			"require(`moment`); require(...args); x.require('moment'); export * from 'moment'; import('moment'); new require('moment'); require(moment);",
		],
		invalid: [
			"require('moment'); require('moment', 1); require?.('moment'); import m from 'moment'; import 'moment';",
		],
	},
	'prefer-i18n-service': {
		valid: [
			"new Intl.Collator(); new Intl['NumberFormat'](); new window.Intl.NumberFormat(); Intl.DateTimeFormat(); new Intl();",
		],
		invalid: [
			'new Intl.DateTimeFormat(); new Intl.RelativeTimeFormat; new Intl.NumberFormat(1, 2).format(3);',
			'class C { static #DateTimeFormat; m(Intl) { new Intl.#DateTimeFormat(); } }',
		],
	},
};
