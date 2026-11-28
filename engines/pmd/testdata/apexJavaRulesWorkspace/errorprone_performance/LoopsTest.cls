@IsTest
private class LoopsTest {
    @IsTest
    static void runAsInLoop() {
        for (User u : [SELECT Id FROM User LIMIT 2]) {
            System.runAs(u) {
                Integer x = 1;
            }
        }
    }
}
