global with sharing class Deserialize {
	global static void castDeserialize(String s, String k) {
		Map<String, String> m = (Map<String, String>) JSON.deserialize(s, Map<String, String>.class);
		if (m.containsKey(k)) {
			List<Account> rows = [SELECT Name FROM Account];
		}
	}
	global static void castDeserializeLiteralKey(String s) {
		Map<String, String> m = (Map<String, String>) JSON.deserialize(s, Map<String, String>.class);
		if (m.containsKey('a')) {
			List<Account> rows = [SELECT Phone FROM Account];
		}
	}
	global static void castDeserializeUntyped(String s, String k) {
		Map<String, Object> m = (Map<String, Object>) JSON.deserializeUntyped(s);
		if (m.containsKey(k)) {
			List<Account> rows = [SELECT Fax FROM Account];
		}
	}
	global static void parameterMap(Map<String, String> m, String k) {
		if (m.containsKey(k)) {
			List<Account> rows = [SELECT Website FROM Account];
		}
	}
	global static void castDeserializeGet(String s, String k) {
		Map<String, String> m = (Map<String, String>) JSON.deserialize(s, Map<String, String>.class);
		String v = m.get(k);
		if (v == 'x') {
			List<Account> rows = [SELECT Industry FROM Account];
		}
	}
	global static void deserializeList(String s) {
		List<String> names = (List<String>) JSON.deserialize(s, List<String>.class);
		if (names.isEmpty()) {
			return;
		}
		List<Account> rows = [SELECT Description FROM Account];
	}
}
