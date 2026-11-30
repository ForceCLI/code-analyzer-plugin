global with sharing class IndexArgs {
	static Boolean hasNamed(String name) {
		return [SELECT Id FROM Account WHERE Name = :name].isEmpty();
	}

	global static void indexInCounterLoop() {
		List<String> names = new List<String>{ 'a', 'b' };
		for (Integer i = 0; i < names.size(); i++) {
			hasNamed(names[i]);
		}
	}

	global static void getInCounterLoop() {
		List<String> names = new List<String>{ 'a', 'b' };
		for (Integer i = 0; i < names.size(); i++) {
			hasNamed(names.get(i));
		}
	}

	global static void constantIndex() {
		List<String> names = new List<String>{ 'a', 'b' };
		hasNamed(names[0]);
	}
}
