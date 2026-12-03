// Anonymous Apex in a class file: no class, enum, interface or trigger
// keyword before the first brace.
Integer count = 1;
final String label = 'x';
@TestVisible static Map<String, Integer> totals;
String prop { get; set; }
System.debug(count);
if (count > 0) {
	count++;
}
for (Integer i = 0; i < 3; i++) {
	count += i;
}
public static void log(String message) {
	System.debug(message);
}
void helper() { }
Integer twice(Integer n) { return n * 2; }
List<Account> accounts = [SELECT Id FROM Account WHERE Name = :label];
