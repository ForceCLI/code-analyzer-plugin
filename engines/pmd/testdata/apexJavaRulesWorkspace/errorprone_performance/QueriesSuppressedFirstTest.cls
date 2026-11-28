@SuppressWarnings('PMD.ApexDoc')
@IsTest(SeeAllData=true)
private class QueriesSuppressedFirstTest {
    @IsTest
    static void seesAllDataFromSecondAnnotation() {
        List<Account> a = [SELECT Id FROM Account];
    }
}
