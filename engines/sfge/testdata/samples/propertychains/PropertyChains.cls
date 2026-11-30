global with sharing class PropertyChains {
	global static Integer staticThenInstanceProperty() {
		return Math.max(PropertyHolder.shared.size, 1);
	}

	global static Integer instancePropertyThroughLocal() {
		PropertyHolder h = new PropertyHolder();
		return Math.max(h.size, 1);
	}
}
