public with sharing class GetInstances {
    @AuraEnabled
    public static Protected_Key__c byUser(Id userId) {
        return Protected_Key__c.getInstance(userId);
    }

    @RemoteAction
    public static String nested(Id userId) {
        return String.valueOf(Protected_Key__c.getInstance(userId));
    }

    public static Protected_Key__c notController(Id userId) {
        return Protected_Key__c.getInstance(userId);
    }

    global static Protected_Key__c literal() {
        return Protected_Key__c.getInstance('hello');
    }

    @AuraEnabled
    public static Protected_Key__C upper(Id userId) {
        return Protected_Key__C.getInstance(userId);
    }

    @AuraEnabled
    public static Protected_Key__c otherVar(Id userId) {
        Id other = userId;
        return Protected_Key__c.getInstance(other);
    }

    @AuraEnabled
    public static Some_Class__c other(Id userId) {
        return SomeClass.getInstance(userId);
    }
}
