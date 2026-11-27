global with sharing class PathArgs {
	public enum Local { A, B }
	global static void threePartName(Holder h) {
		save(h.inner.name);
	}
	global static void twoPartName(Inner i) {
		save(i.name);
	}
	global static void nestedEnumBySimpleName() {
		logLocal(Local.A);
	}
	global static void typeFromForName(String className) {
		describe(Type.forName(className));
	}
	static void save(String s) {
		insert new Account(Name = s);
	}
	static void logLocal(Local c) {
		insert new Account(Name = 'local');
	}
	static void describe(Type t) {
		insert new Account(Name = 'type');
	}
	public class Holder {
		public Inner inner;
	}
	public class Inner {
		public String name;
	}
}
