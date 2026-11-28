public with sharing class Passwords {
    @AuraEnabled
    public static void setPass(Id userId, String password) {
        System.setPassword(userId, password);
        setPassword(userId, password);
    }

    @AuraEnabled
    public static void setPassFromRecord(User u) {
        System.setPassword(u.Id, 'x');
    }

    global static void resetPassword(Id userId, Boolean sendUserEmail) {
        System.resetPassword(userId, sendUserEmail);
        System.resetPasswordWithEmailTemplate(userId, sendUserEmail, 'tmpl');
        System.movePassword(userId, userId);
    }

    public static void notController(Id userId, String password) {
        System.setPassword(userId, password);
    }

    public class Inner {
        @AuraEnabled
        public void inner(Id userId) {
            System.resetPassword(userId, true);
        }
    }

    private static void setPassword(Id a, String b) {}
}
