trigger T on Account (before insert, after update) {
	Integer x = 5;
	final String s;
	for (Account a : Trigger.new) { a.Name = 'x'; }
	void helper() {}
	System.debug(Trigger.isInsert);
}
