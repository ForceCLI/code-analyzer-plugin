global with sharing class SafeEntry {
	global static void viaOmitted() {
		Worker.work();
	}
	global static void viaWithout() {
		Unsafe.work();
	}
	global static void viaChild() {
		ChildOfSafe.work();
	}
}
