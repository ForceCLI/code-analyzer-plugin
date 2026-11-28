public with sharing class CrudHelpers {
    public CrudHelpers() {
        checkCase();
    }

    static {
        Boolean b = Schema.sObjectType.Lead.isCreateable();
    }

    private void checkCase() {
        Boolean b = Schema.sObjectType.Case.isUpdateable();
    }

    private void checkTask() {
        Boolean b = Schema.sObjectType.Task.isDeletable();
    }

    public void viaConstructor(Case c, Lead l) {
        update c;
        insert l;
        delete c;
    }

    public void viaCall(Task t) {
        checkTask();
        delete t;
        insert t;
    }

    public void viaEsapi(Event e) {
        ESAPI.accessController().isAuthorizedToCreate(Event.sObjectType, new List<String>{ 'Subject' });
        insert e;
        update e;
    }

    public void viaAuthorizationUtil(Note n, Attachment att) {
        AuthorizationUtil.assertCreateable(Note.sObjectType);
        insert n;
        update n;
        if (AuthorizationUtil.isUpsertable(Attachment.sObjectType)) {
            upsert att;
        }
    }

    public void afterTheDml(Solution s) {
        insert s;
        Boolean b = Schema.sObjectType.Solution.isCreateable();
    }

    public class Inner {
        public void innerInsert(Account a) {
            insert a;
        }
    }
}
