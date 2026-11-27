global class NullCheckNullCheckElseOk5 {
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
		if (accountWithNullName.Name == null) {
			return;
		} else {
			Account a = [
				SELECT
					Name
				FROM
					Account
				WHERE
					Name = :accountWithNullName.Name
				LIMIT 1
			];
		}
	}
}
