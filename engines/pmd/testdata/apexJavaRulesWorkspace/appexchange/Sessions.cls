public with sharing class Sessions {
    public Sessions() {
        String userInfoSessionId1 = '{!API.Session_ID}';
        userInfoSessionId1 = '{!api.session_id}';
        String notOne = 'API.Session_ID';
        String s1 = UserInfo.getSessionId();
        s1 = System.UserInfo.getSessionId();
        s1 = String.valueOf(UserInfo.getSessionId());
        s1 = UserInfo.getSessionId().substring(0, 5);
        s1 = getSessionId();
        log('Session ' + '{!API.Session_ID}');
    }

    private String getSessionId() { return ''; }
    private void log(String s) {}

    public class Inner {
        public String get() {
            return UserInfo.getSessionId();
        }
    }
}
