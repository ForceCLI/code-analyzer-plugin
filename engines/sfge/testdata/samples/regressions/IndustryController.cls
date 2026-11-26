public with sharing class IndustryController {
    @AuraEnabled(cacheable=true)
    public static List<Account> getAccounts(String industry) {
        // The bind variable is reported at its name, after the colon.
        return [SELECT Id, Name, Industry FROM Account WHERE Industry = :industry];
    }
}
