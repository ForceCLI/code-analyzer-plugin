@IsTest
public class XssUrlParamTest {
    public String a() {
        String p = ApexPages.currentPage().getParameters().get('p');
        return p;
    }
}
