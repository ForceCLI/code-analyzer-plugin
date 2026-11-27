trigger Trig on Contact (before insert, before update, after delete, after undelete, before delete, after insert, after update, before undelete) {
	List<Contact> cs = Trigger.new;
	static final Integer MAX = 5;
	public class Helper { void go() {} }
	if (Trigger.isBefore) { for (Contact c : cs) { c.LastName = c.LastName?.trim(); } }
	Integer local;
	local = 3;
	switch on Trigger.operationType { when BEFORE_INSERT { } when else { } }
}
