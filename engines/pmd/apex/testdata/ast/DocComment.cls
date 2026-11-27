/** doc */
public class Foo {
	private Integer x = 1, y;
	public String name { get; set; }
	// NOPMD
	public void bar(String s) {
		if (s != null) { System.debug(s); } else if (x > 1) x++; else { return; }
		List<Account> a = [SELECT Id FROM Account WHERE Name = :s];
	}
}
