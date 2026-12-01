public with sharing class Describer {
	private static Map<String, Schema.SObjectType> gd;
	private static Map<String, Schema.DescribeSObjectResult> objectDescribes = new Map<String, Schema.DescribeSObjectResult>();
	public static Schema.DescribeSObjectResult describe(String name) {
		if (!objectDescribes.containsKey(name)) {
			fill(name);
		}
		return objectDescribes.get(name);
	}
	static void fill(String name) {
		if (gd == null) {
			gd = Schema.getGlobalDescribe();
		}
		objectDescribes.put(name, gd.get(name).getDescribe());
	}
	public static Schema.SObjectType typeOf(String name) {
		if (gd == null) {
			gd = Schema.getGlobalDescribe();
		}
		return gd.get(name);
	}
}
