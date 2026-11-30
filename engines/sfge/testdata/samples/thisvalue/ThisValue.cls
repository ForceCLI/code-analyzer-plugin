global with sharing class ThisValue {
	global static void passedAsArgument() {
		new ThisValueService().runWithThis();
	}

	global static void assignedToLocal() {
		new ThisValueService().callThroughLocal();
	}

	global static void passedNewInstance() {
		new ThisValueService().runWithNew();
	}

	global static void returned() {
		new ThisValueService().self().rows();
	}
}
