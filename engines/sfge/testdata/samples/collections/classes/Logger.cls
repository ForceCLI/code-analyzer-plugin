public with sharing class Logger {
	private List<String> messages = new List<String>();
	public void add(String message) {
		messages.add(message);
	}
	public void flush() {
		if (messages.isEmpty()) {
			return;
		}
		insert new Account(Name = 'flush');
	}
}
