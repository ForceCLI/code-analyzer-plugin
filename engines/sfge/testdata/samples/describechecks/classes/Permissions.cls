public with sharing class Permissions {
	public static void requireReadable(Schema.SObjectType objectType, Schema.SObjectField field) {
		if (!field.getDescribe().isAccessible()) {
			throw new PermissionException('no access to ' + objectType);
		}
	}
	public static Boolean readable(Schema.SObjectField field) {
		return field.getDescribe().isAccessible();
	}
	public static Boolean canRead(Schema.SObjectType objectType, String fieldName) {
		if (!objectType.getDescribe().fields.getMap().get(fieldName).getDescribe().isAccessible()) {
			return false;
		}
		return true;
	}
	public class PermissionException extends Exception {}
}
