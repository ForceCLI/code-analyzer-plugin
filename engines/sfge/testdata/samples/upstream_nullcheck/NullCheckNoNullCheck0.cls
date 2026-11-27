global class NullCheckNoNullCheck0 {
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
				Name = :nullInstanceVariable
			LIMIT 1
		];
	}
}
