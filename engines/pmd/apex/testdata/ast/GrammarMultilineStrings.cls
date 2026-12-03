public class GrammarMultilineStrings {
	String plain = '''
line one
  line two
''';
	String escapes = '''
\''' escaped \n tab\t \u00e9''';
	String empty = '''
''';

	@InvocableMethod(label='''
Label''' description='d')
	public static List<String> run(List<String> values) {
		switch on values[0] {
			when '''
abc''' {
				return values;
			}
			when else {
				return null;
			}
		}
	}

	void queries() {
		List<Account> a = [SELECT Id FROM Account WHERE Name = '''
Acme''' OR Name IN ('x', '''
y''')];
		List<List<SObject>> r = [FIND 'x' RETURNING Account WITH DIVISION = '''
Global'''];
	}
}
