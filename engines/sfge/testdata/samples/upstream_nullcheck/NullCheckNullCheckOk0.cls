global class NullCheckNullCheckOk0 {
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
		if (nullInstanceVariable != null) {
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
}
