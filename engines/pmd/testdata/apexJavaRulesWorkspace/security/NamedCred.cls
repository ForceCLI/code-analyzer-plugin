public class NamedCred {
    private static final String AUTH_HEADER = 'Authorization';
    private static final String CRED = '{!$Credential.Password}';
    public void a(String token) {
        HttpRequest req = new HttpRequest();
        req.setHeader('Authorization', 'Bearer ' + token);
        req.setHeader('authorization', token);
        req.setHeader(AUTH_HEADER, token);
        req.setHeader('Authorization', '{!$Credential.AuthorizationHeaderValue}');
        req.setHeader('Authorization', 'Basic ' + CRED);
        String header = 'Authorization';
        req.setHeader(header, 'x');
        String credLocal = '{!$Credential.UserName}';
        req.setHeader(AUTH_HEADER, credLocal);
        req.setHeader('Content-Type', 'application/json');
        req.setHeader('Authorization' + '', token);
    }
}
