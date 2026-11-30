global with sharing class Interfaces {
	global static Boolean viaReturnedInterface() {
		return Rates.getInstance().enabled();
	}
	global static Boolean viaLocalOfInterfaceType() {
		Rates.Api api = Rates.getInstance();
		return api.enabled();
	}
	global static Boolean viaParameter(Rates.Api api) {
		return api.enabled();
	}
	global static List<Account> viaOverride() {
		Shapes.Shape shape = Shapes.square();
		return shape.load();
	}
	global static List<Account> viaBaseClass() {
		Shapes.Shape shape = new Shapes.Shape();
		return shape.load();
	}
}
