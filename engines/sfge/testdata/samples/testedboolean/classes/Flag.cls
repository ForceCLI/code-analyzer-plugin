public with sharing class Flag {
	private static Boolean enabled = false;

	public static Boolean isEnabled() {
		enabled = Math.random() > 0.5;
		if (enabled) {
			System.debug('enabled');
		}
		return enabled;
	}
}
