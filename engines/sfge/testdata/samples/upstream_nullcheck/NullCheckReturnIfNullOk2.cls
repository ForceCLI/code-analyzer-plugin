global class NullCheckReturnIfNullOk2 {
	String nullInstanceVariable = null;
	String emptyString = '';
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
		if (emptyString == null) {
			return;
		}
		Account a = [
			SELECT
				Name
			FROM
				Account
			WHERE
				Name = :emptyString
			LIMIT 1
		];
	}
}
