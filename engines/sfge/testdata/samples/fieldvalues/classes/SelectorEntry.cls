global with sharing class SelectorEntry {
	global static void readOnly() {
		new Selector(false).selectAll();
	}
	global static void throughLocal() {
		Selector s = new Selector(true);
		s.selectAll();
	}
}
