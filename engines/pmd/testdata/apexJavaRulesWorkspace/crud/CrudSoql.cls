public with sharing class CrudSoql {
    private List<Account> fieldQuery = [SELECT Id FROM Account];
    private Contact checkedField;

    public List<Account> unchecked() {
        List<Account> accounts = [SELECT Id, Name FROM Account WHERE Name = 'x'];
        accounts = [SELECT Id FROM Account];
        for (Contact c : [SELECT Id FROM Contact]) {
            System.debug(c);
        }
        return [SELECT Id FROM Account LIMIT 1];
    }

    public Account modes() {
        Account a = [SELECT Id FROM Account WITH SECURITY_ENFORCED];
        Account b = [SELECT Id FROM Account WITH USER_MODE];
        Account c = [SELECT Id FROM Account WITH SYSTEM_MODE];
        Account d = [SELECT Id FROM Account WHERE Name = 'with security_enforced'];
        Account e = [select id from account with user_mode];
        return a;
    }

    public List<Opportunity> checked() {
        if (!Schema.sObjectType.Opportunity.isAccessible()) {
            return null;
        }
        List<Opportunity> opps = [SELECT Id, (SELECT Id FROM OpportunityLineItems) FROM Opportunity];
        return opps;
    }

    public Integer counted() {
        Integer n = [SELECT COUNT() FROM Lead];
        return n;
    }

    public Account property {
        get {
            return [SELECT Id FROM Account];
        }
    }
}
