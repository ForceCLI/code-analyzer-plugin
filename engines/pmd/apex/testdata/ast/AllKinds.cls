/**
 * Class doc
 */
@IsTest(SeeAllData=true)
global with sharing class All extends Base implements Comparable, Database.Batchable<SObject> {
	public enum Color { RED, GREEN }
	public interface Shape extends Other { Integer area(); }
	static { Integer z = 1; }
	{ Integer w = 2; }
	/** field doc */
	private static final Map<String, List<Integer>> M = new Map<String, List<Integer>>();
	public All() { this(1); }
	public All(Integer i) { super(i); }
	@TestVisible
	private transient Integer counter { get { return counter; } private set; }
	public override Integer compareTo(Object o) {
		Integer[] arr = new Integer[3];
		arr[0] = 1;
		Integer v = arr[0];
		v += 2;
		v = -v;
		++v;
		v--;
		Boolean b = !(v > 1) && v <= 3 || v == 2;
		Integer bits = v << 2 | v & 1 ^ 3;
		String s = (String) o;
		Object n = s ?? 'x';
		Integer t = b ? 1 : 2;
		Boolean inst = o instanceof Account;
		Type ty = Account.class;
		Account acc = new Account(Name = 'x');
		Set<Id> ids = new Set<Id>{acc.Id};
		List<Account> accs = new List<Account>();
		List<Account> q = [SELECT Id FROM Account WHERE Id IN :ids LIMIT :v];
		List<List<SObject>> sr = [FIND 'x' IN ALL FIELDS RETURNING Account];
		insert acc;
		update as user accs;
		upsert acc Account.Id;
		delete acc;
		undelete acc;
		merge acc acc;
		for (Integer i = 0, j = 1; i < 10; i++) { continue; }
		for (Account a : accs) break;
		while (v > 0) v--;
		do { v++; } while (v < 5);
		try { throw new MyException('x'); } catch (DmlException e) { /* c */ } catch (Exception e) {} finally { v = 0; }
		System.runAs(new User()) { v = 1; }
		String nm = acc?.Name;
		this.counter = 1;
		super.foo();
		Trigger.new.size();
		return v;
	}
}
