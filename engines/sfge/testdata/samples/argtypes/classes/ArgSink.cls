public with sharing class ArgSink {
	public static void byId(Id i) {
		insert new Contact(LastName = 'id');
	}
	public static void bySet(Set<Id> s) {
		insert new Contact(LastName = 'set');
	}
	public static void byString(String s) {
		insert new Lead(Company = 'string');
	}
	public static void byList(List<SObject> l) {
		insert new Opportunity(Name = 'list');
	}
	public static void byException(Exception e) {
		insert new Case(Subject = 'exception');
	}
	public static void byType(Type t) {
		insert new Task(Subject = 'type');
	}
	public static Id lookup(String n) {
		return null;
	}
}
