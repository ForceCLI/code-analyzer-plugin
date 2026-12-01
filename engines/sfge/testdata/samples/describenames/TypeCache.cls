public with sharing class TypeCache {
	private static Map<Schema.SObjectType, Schema.DescribeSObjectResult> byType = new Map<Schema.SObjectType, Schema.DescribeSObjectResult>();
	public static Schema.DescribeSObjectResult describe(Schema.SObjectType objType) {
		if (!byType.containsKey(objType)) {
			Schema.DescribeSObjectResult d = objType.getDescribe();
			byType.put(d.getSObjectType(), d);
		}
		return byType.get(objType);
	}
	public static Boolean canDelete(Schema.SObjectType objType) {
		return describe(objType).isDeletable();
	}
}
