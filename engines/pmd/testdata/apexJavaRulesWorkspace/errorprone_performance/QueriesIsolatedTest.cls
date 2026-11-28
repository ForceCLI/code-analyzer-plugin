@IsTest
private class QueriesIsolatedTest {
    @IsTest
    static void isolated() {
        List<Account> a = [SELECT Id FROM Account];
    }

    @IsTest(SeeAllData=true)
    static void methodSeesAllData() {
        List<Account> a = [SELECT Id FROM Account];
    }

    @IsTest(SeeAllData='true')
    static void stringValue() {
        List<Account> a = [SELECT Id FROM Account];
    }
}
