global class NullCheckNullCheckOk1 {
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
		if (this.nullInstanceVariable != null) {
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
}
