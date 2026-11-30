global with sharing class Qf {
	static final Integer LIM = 10;
	global static void formatAccountStatic() {
		String tmpl = 'SELECT Id, Name FROM Account LIMIT {0}';
		String q = String.format(tmpl, new List<String>{ String.valueOf(LIM) });
		List<Account> r = Database.query(q);
	}
	global static void formatAccountLiteral() {
		String tmpl = 'SELECT Id, Name FROM Account LIMIT {0}';
		String q = String.format(tmpl, new List<String>{ '10' });
		List<Account> r = Database.query(q);
	}
	global static void formatRecordTypeLiteral(String t) {
		String tmpl = 'SELECT Id, Name FROM RecordType WHERE SObjectType = :t LIMIT {0}';
		String q = String.format(tmpl, new List<String>{ '10' });
		List<RecordType> r = Database.query(q);
	}
	global static void recordTypeLiteral(String t) {
		String q = 'SELECT Id, Name FROM RecordType WHERE SObjectType = :t LIMIT 10';
		List<RecordType> r = Database.query(q);
	}
}
