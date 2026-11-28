public class DangerousMethods {
    Boolean authEnabled = true;
    String sessionToken;
    public void run(String password, String userPwdId, String sessionId) {
        Boolean isPassword = false;
        Configuration.disableTriggerCRUDSecurity();
        System.debug(password);
        System.debug('x' + sessionToken + password);
        System.debug(authEnabled);
        System.debug(isPassword);
        System.debug(userPwdId);
        System.debug(sessionId);
        system.DEBUG(LoggingLevel.INFO, samlResponse());
    }
    String samlResponse() { return ''; }
    public class Inner {
        void a(String pass) { System.debug(pass); }
    }
}
