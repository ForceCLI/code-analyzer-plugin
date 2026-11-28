@IsTest(SeeAllData=true)
private class QueriesTest {
    @IsTest
    static void seesAllDataFromClass() {
        List<Account> a = [SELECT Id FROM Account];
    }

    @IsTest(SeeAllData=false)
    static void methodOverridesClass() {
        List<Account> a = [SELECT Id FROM Account];
    }

    static testMethod void legacyTestMethod() {
        List<Account> a = [SELECT Id FROM Account];
    }

    static void helper() {
        List<Account> a = [SELECT Id FROM Account];
    }
}
