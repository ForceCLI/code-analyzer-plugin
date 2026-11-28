@IsTest
private class OldApiTest {
    @IsTest
    static void query() {
        List<Account> a = [SELECT Id FROM Account WITH SECURITY_ENFORCED];
    }
}
