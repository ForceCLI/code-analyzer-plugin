public virtual inherited sharing class Misc extends Parent.Inner implements I1<String>, I2 {
	public Misc() { super(); }
	{ System.debug('instance init'); }
	static { System.debug('static init'); }
	public abstract Integer abs();
	webservice static testMethod void ws() {}
	private Integer[] arr = new Integer[]{};
	private List<Integer> li = new List<Integer>{1, 2};
	private Set<String> ss = new Set<String>();
	private Map<Id, Account> ma = new Map<Id, Account>([SELECT Id FROM Account]);
	public Object m(Integer x) {
		x = x >>> 2;
		x >>= 1;
		x <<= 1;
		x = x >> 1;
		x |= 1; x &= 1; x ^= 1; x -= 1; x *= 2; x /= 2;
		Boolean b = x === 1 || x !== 2 || x <> 3 || x >= 1;
		Object o = (Object) x;
		Integer neg = -x, pos = +x, inv = ~x;
		--x;
		List<Account> accs = [SELECT Id, (SELECT Id FROM Contacts WHERE Name = :name) FROM Account WHERE Id IN :ids AND Name LIKE :pattern ORDER BY Name LIMIT 10 OFFSET :off];
		List<AggregateResult> ar = [SELECT COUNT(Id) c FROM Account GROUP BY Name HAVING COUNT(Id) > :minCount];
		List<List<SObject>> res = [FIND :term IN ALL FIELDS RETURNING Account(Id WHERE Name = :n LIMIT :lim), Contact LIMIT :total];
		Account a = new Account(Name = 'x', Owner.Name = 'y');
		Type t = List<String>.class;
		String s = Schema.SObjectType.Account.getName();
		Integer len = a?.Name?.length();
		a.Name = 'z';
		arr[0] = arr[1];
		this.li.add(1);
		new Misc().m(1);
		for (;;) { break; }
		for (Integer i = 0; i < 1; i++) ;
		while (true) ;
		if (x == 1) return null; else if (x == 2) { return 1; }
		insert as system a;
		upsert as user accs Account.Name;
		return x instanceof Integer ? 'a' : 'b';
	}
	public enum E { A, B }
	public interface Shape { void draw(); Integer area(String unit); }
}
