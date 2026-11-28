public class XssUrlParam {
    String fieldParam = ApexPages.currentPage().getParameters().get('f');
    public String a() {
        String p = ApexPages.currentPage().getParameters().get('p');
        String copy = p;
        String concatenated = 'x' + p;
        doSomething(p);
        doSomething(String.escapeHtml4(p));
        Integer n = Integer.valueOf(p);
        Id recordId = ApexPages.currentPage().getParameters().get('id');
        doSomething(recordId);
        String combined;
        combined = 'a' + ApexPages.currentPage().getParameters().get('q');
        return p;
    }
    public String b() {
        return 'prefix' + ApexPages.currentPage().getParameters().get('b');
    }
    public String c() {
        return String.valueOf(ApexPages.currentPage().getParameters().get('c'));
    }
    public String d() {
        return fieldParam;
    }
    void doSomething(Object o) {}
}
