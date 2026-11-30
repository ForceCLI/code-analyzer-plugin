public with sharing class Recorder {
	private List<Exception> exceptions = new List<Exception>();

	public static void save(Exception e) {
		insert new Account(Name = 'save');
	}

	public static void saveName(String id, String name) {
		insert new Opportunity(Name = name);
	}

	public void add(Exception e) {
		exceptions.add(e);
	}

	public void log() {
		if (exceptions.isEmpty()) {
			return;
		}
		insert new Contact(LastName = 'log');
	}
}
