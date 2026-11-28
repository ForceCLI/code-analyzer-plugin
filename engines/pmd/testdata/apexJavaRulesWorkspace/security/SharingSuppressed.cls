@SuppressWarnings('PMD.ApexSharingViolations')
public class SharingSuppressed {
    void a() { undelete [SELECT Id FROM Account ALL ROWS]; }
}
