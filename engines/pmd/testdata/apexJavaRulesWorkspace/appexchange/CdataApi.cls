public with sharing class CdataApi {
    public List<Account> query() {
        String q = 'SELECT Id FROM Account WITH  SECURITY_ENFORCED';
        String other = 'with security_enforced';
        return [SELECT Id FROM Account WITH SECURITY_ENFORCED];
    }

    public List<Account> plain() {
        return [SELECT Id FROM Account];
    }
}
