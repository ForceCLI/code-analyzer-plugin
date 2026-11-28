public with sharing class Headers {
    public static void makeHttpCall(String partAuth, String authHeaderName) {
        HttpRequest req = new HttpRequest();
        req.setHeader('Authorization', 'Bearer ' + partAuth + 'base64encodedhardcodedvalue');
        req.setHeader('APIKey', 'Bearer ' + partAuth);
        req.setHeader('APIPassword', 'Bearer ' + partAuth + 'base64encodedhardcodedvalue');
        req.setHeader('Authorization', '{!$Credential.Password}');
        req.setHeader('Authorization', '{!$Credential.UserName} and more text');
        req.setHeader(authHeaderName, 'someHardcodedSecretValue');
        req.setHeader(authHeaderName + 'X-Token', 'someHardcodedSecretValue');
        req.setHeader('Content-Type', 'application/json');
        req.setHeader('Authorization', 'Bearer ' + UserInfo.getSessionId());
        req.setHeader('X-Secret', '   ');
        setHeader('X-Secret', 'value12345');
    }

    private static void setHeader(String a, String b) {}
}
