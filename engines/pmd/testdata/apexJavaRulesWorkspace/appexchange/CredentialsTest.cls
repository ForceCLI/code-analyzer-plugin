@IsTest
private class CredentialsTest {
    static final String password = 'test11';

    @IsTest
    static void testIt() {
        String apiKey = 'newapikey';
        String password2;
        password2 = 'hardcoded password';
        System.setPassword(UserInfo.getUserId(), 'hard coded password');
        String s = UserInfo.getSessionId();
        String t = '{!API.Session_ID}';
    }
}
