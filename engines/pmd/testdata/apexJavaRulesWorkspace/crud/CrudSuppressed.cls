public with sharing class CrudSuppressed {
    @SuppressWarnings('PMD.ApexCRUDViolation')
    public void suppressed() {
        insert new Account(Name = 'x');
    }

    public void nopmd() {
        insert new Account(Name = 'x'); // NOPMD
    }
}
