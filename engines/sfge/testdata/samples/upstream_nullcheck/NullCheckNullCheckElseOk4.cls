global class NullCheckNullCheckElseOk4 {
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
		if (methodScopeAccount.Name == null) {
			return;
		} else {
			Account a = [
				SELECT
					Name
				FROM
					Account
				WHERE
					Name = :methodScopeAccount.Name
				LIMIT 1
			];
		}
	}
}
