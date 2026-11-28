public with sharing class LiteralPassword {
    @AuraEnabled
    public static void setFixed() {
        System.setPassword('005000000000000AAA', 'fixed password');
    }

    @AuraEnabled
    public static void reset(Id userId) {
        System.resetPassword(userId, true);
    }
}
