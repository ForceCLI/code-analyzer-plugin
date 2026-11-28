public inherited sharing class SharingDeclared {
    public void a() { List<List<SObject>> r = [FIND 'x' IN ALL FIELDS RETURNING Account(Name)]; }
    public class Inner {
        void b() { Database.insert(new Account()); }
    }
}
