public class Distance {
void m() { List<Account> a = [SELECT Id FROM Account WHERE DISTANCE(Loc__c, GEOLOCATION(:lat, :lng), 'mi') < 20 ORDER BY DISTANCE(Loc__c, GEOLOCATION(:lat, :lng), 'mi')]; }
}
