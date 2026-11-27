global with sharing class ConstantBinds {
	private static final String LOCAL_OPEN = 'Open';
	global void otherClassConstant() {
		String openLabel = BindConstants.OPEN;
		List<Account> a = [SELECT Id FROM Account WHERE Name = :openLabel];
	}
	global void sameClassConstant() {
		String openLabel = LOCAL_OPEN;
		List<Account> a = [SELECT Id FROM Account WHERE Name = :openLabel];
	}
	global void afterCall() {
		BindConstants.touch();
		String openLabel = BindConstants.OPEN;
		List<Account> a = [SELECT Id FROM Account WHERE Name = :openLabel];
	}
	global void literal() {
		String openLabel = 'Open';
		List<Account> a = [SELECT Id FROM Account WHERE Name = :openLabel];
	}
}
