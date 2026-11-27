global class NullCheckNoNullCheck1 {
	String nullInstanceVariable = null;
	Account accountWithNullName = new Account(name = null);
	global void foo(String methodParameterVariable) {
		Account methodScopeAccount = [
			SELECT
				Name
			FROM
				Account
			WHERE
				Name = 'Jane'
			LIMIT 1
		];
		Account a = [
			SELECT
				Name
			FROM
				Account
			WHERE
				Name = :this.nullInstanceVariable
			LIMIT 1
		];
	}
}
