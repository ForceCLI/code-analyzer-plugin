global with sharing class StaticEntry {
	global void logs() {
		Logger.log('x');
	}
	global void creates() {
		Holder h = new Holder();
	}
	global void noUse() {
		Integer i = 1;
	}
}
