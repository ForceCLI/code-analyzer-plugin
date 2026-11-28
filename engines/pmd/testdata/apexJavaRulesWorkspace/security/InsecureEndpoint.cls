public class InsecureEndpoint {
    String endpointField = 'http://field.example.com';
    String secureField = 'https://secure.example.com';
    public void send() {
        HttpRequest req = new HttpRequest();
        req.setEndpoint('http://literal.example.com');
        req.setEndpoint('HTTP://UPPER.example.com');
        req.setEndpoint('https://secure.example.com');
        req.setEndpoint(endpointField);
        req.setEndpoint(secureField);
        String local = 'http://local.example.com';
        req.setEndpoint(local);
        String concatenated = 'http://concat.example.com' + '/path';
        req.setEndpoint(concatenated);
        req.setEndpoint('http://a.example.com' + '/path');
        String assigned;
        assigned = 'http://assigned.example.com';
        req.setEndpoint(assigned);
        req.setEndpoint('http://');
        HttpResponse res = new Http().send(buildRequest('http://nested.example.com'));
    }
    HttpRequest buildRequest(String url) {
        HttpRequest r = new HttpRequest();
        r.setEndpoint(url);
        return r;
    }
}
