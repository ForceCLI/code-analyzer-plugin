global with sharing class QueryStrings {
	global static List<Account> builtInLoop(List<String> fields) {
		String q = 'SELECT Id';
		for (String f : fields) {
			q += ', ' + f;
		}
		q += ' FROM Account';
		return Database.query(q);
	}

	global static List<Account> builtWithJoin(List<String> fields) {
		String q = 'SELECT ' + String.join(fields, ', ') + ' FROM Account';
		return Database.query(q);
	}

	global static List<Account> builtByBuilder(String field) {
		String q = new QueryBuilder().withField(field).build();
		return Database.query(q);
	}

	global static List<Account> builtByBuilderFromLiteral() {
		String q = new QueryBuilder().withField('Name').build();
		return Database.query(q);
	}

	global static List<Account> concatenatedInCall(String field) {
		return Database.query('SELECT ' + field + ' FROM Account');
	}

	public with sharing class QueryBuilder {
		String field;

		public QueryBuilder withField(String f) {
			field = f;
			return this;
		}

		public String build() {
			return 'SELECT ' + field + ' FROM Account';
		}
	}
}
