public without sharing class Logger {
	public static Boolean enabled = Test.isRunningTest() ? false : Settings.load();
	public static void log(String message) {
		System.debug(message);
	}
}
