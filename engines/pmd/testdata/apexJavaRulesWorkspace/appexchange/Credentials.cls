public with sharing class Credentials {
    public static final String password = 'test11';
    public static final String apikey = 'something';
    public final Integer passcode = 11111;
    private String jwtToken = 'abc' + 'defghij' + 'TOKEN' + 'xy';
    private String secretKey = String.valueOf('notreported');
    private String oauthValue = 'Bearer';
    private String sessionId = 'abcdefgh'; // NOPMD
    @SuppressWarnings('PMD.AvoidHardcodedCredentialsInFieldDecls')
    private String saltValue = 'abcdefgh';
    private String plain = 'abcdefgh';

    public void declarations(String userId) {
        String apiKey = 'newapikey';
        String newPassword1 = '';
        Integer passwordIndex = 5;
        string cookieValue = 'chocolate chip';
        Object hashValue = 'not a string type';
        List<String> tokens = new List<String>{'abcdefgh'};
    }

    public void assignments(String userId) {
        String newPassword = '';
        newPassword = 'hardcoded password';
        newPassword = newPassword + 'some other value';
        this.secretKey = 'another secret';
        String other;
        other = secretToken = 'nested assignment';
        newPassword = String.valueOf('in a call');
        setPassword(userId, 'hard coded password');
        System.setPassword(userId, newPassword);
        System.setPassword(userId, 'x' + newPassword);
    }

    private String secretToken;
    private void setPassword(String a, String b) {}
}
