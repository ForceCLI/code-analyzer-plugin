trigger SessionTrigger on Account (before insert) {
    String s = UserInfo.getSessionId();
    String t = '{!API.Session_ID}';
    String password = 'trigger password';
    FeatureManagement.changeProtection('A', 'CustomObject', 'Unprotected');
    List<Account> a = [SELECT Id FROM Account WITH SECURITY_ENFORCED];
}
