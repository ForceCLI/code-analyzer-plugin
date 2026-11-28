public with sharing class CrudTestMethod {
    @IsTest
    static void insideTest() {
        insert new Account(Name = 'x');
        List<Account> a = [SELECT Id FROM Account];
    }

    public void outside() {
        insert new Account(Name = 'x');
    }
}
