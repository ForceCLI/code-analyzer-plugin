trigger Trigger1 on Account (before insert) {
    List<Account> accounts = [SELECT Id FROM Account];
    String p = ApexPages.currentPage().getParameters().get('p');
    String copy = p;
    HttpRequest req = new HttpRequest();
    req.setEndpoint('http://trigger.example.com');
}
