public with sharing class Protection {
    @AuraEnabled
    public static void unprotect(String objectName) {
        FeatureManagement.changeProtection(objectName, 'CustomObject', 'Unprotected');
        System.FeatureManagement.changeProtection(objectName, 'CustomObject', 'unprotected');
        FeatureManagement.changeProtection(objectName, 'CustomObject', 'Protected');
        SomeOther.changeProtection(objectName, 'CustomObject', 'Unprotected');
    }

    public static void notController(String objectName) {
        FeatureManagement.changeProtection(objectName, 'CustomObject', 'Unprotected');
    }

    public class Inner {
        @AuraEnabled
        public void inner(String objectName) {
            FeatureManagement.changeProtection(objectName, 'CustomPermission', 'Unprotected');
        }
    }
}
