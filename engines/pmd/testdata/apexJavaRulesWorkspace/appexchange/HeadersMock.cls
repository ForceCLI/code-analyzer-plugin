public class HeadersMock implements HttpCalloutMock {
    public HttpResponse respond(HttpRequest req) {
        HttpResponse res = new HttpResponse();
        res.setHeader('Authorization', 'Bearer hardcodedvalue');
        String key = UserInfo.getSessionId();
        return res;
    }
}
