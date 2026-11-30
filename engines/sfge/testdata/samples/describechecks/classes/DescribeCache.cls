public with sharing class DescribeCache {
	private static Map<String, Schema.SObjectType> globalDescribe;
	private static Map<String, Schema.DescribeSObjectResult> objectDescribes = new Map<String, Schema.DescribeSObjectResult>();
	public static Schema.DescribeSObjectResult getObjectDescribe(String objectName) {
		objectName = objectName.toLowerCase();
		if (!objectDescribes.containsKey(objectName)) {
			fill(objectName);
		}
		return objectDescribes.get(objectName);
	}
	private static void fill(String objectName) {
		if (globalDescribe == null) {
			globalDescribe = Schema.getGlobalDescribe();
		}
		objectDescribes.put(objectName, globalDescribe.get(objectName).getDescribe());
	}
	public static Boolean canDelete(String objectName) {
		if (!getObjectDescribe(objectName).isDeletable()) {
			return false;
		}
		return true;
	}
}
