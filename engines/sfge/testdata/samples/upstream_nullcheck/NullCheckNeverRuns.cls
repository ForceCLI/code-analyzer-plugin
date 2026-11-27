global class NullCheckNeverRuns {
	global void foo() {
		String emptyString = '';
		if (emptyString == null) {
			Account a = [
				SELECT
					Name,
					BillingState
				FROM
					Account
				WHERE
					Name = :emptyString
				LIMIT 1
			];
		}
	}
}
