public without sharing class Rates implements Rates.Api {
	public interface Api {
		Boolean enabled();
	}
	private static Api instance;
	public static Api getInstance() {
		if (instance == null) {
			instance = new Rates();
		}
		return instance;
	}
	public Boolean enabled() {
		return Database.query('SELECT Id FROM DatedConversionRate LIMIT 1').size() == 1;
	}
}
