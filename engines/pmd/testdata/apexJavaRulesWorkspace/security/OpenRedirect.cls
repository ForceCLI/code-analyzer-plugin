public class OpenRedirect {
    String safeField = '/apex/Home';
    String unsafeField;
    public PageReference a(String target) {
        return new PageReference(target);
    }
    public PageReference b() {
        String literal = '/apex/Page';
        return new PageReference(literal);
    }
    public PageReference c() {
        return new PageReference(safeField);
    }
    public PageReference d() {
        return new PageReference(unsafeField);
    }
    public PageReference e(String id) {
        String prefixed = '/apex/Page?id=' + id;
        return new PageReference(prefixed);
    }
    public PageReference f(String host) {
        return new PageReference(host + '/path');
    }
    public PageReference g() {
        String later;
        later = '/apex/' + 'Page';
        return new pagereference(later);
    }
    @IsTest
    static void testIt() {
        PageReference p = new PageReference(ApexPages.currentPage().getUrl());
    }
}
