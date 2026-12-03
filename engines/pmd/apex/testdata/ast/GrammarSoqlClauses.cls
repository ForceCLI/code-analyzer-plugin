public class GrammarSoqlClauses {
	void m(Integer v, Object opts, String name, Integer x) {
		List<AggregateResult> a = [SELECT CALENDAR_YEAR(CreatedDate) y, COUNT(Id) FROM Account GROUP BY CALENDAR_YEAR(CreatedDate)];
		List<AggregateResult> b = [SELECT Name, COUNT(Id) FROM Account GROUP BY ROLLUP(Name, CALENDAR_MONTH(CreatedDate)) HAVING COUNT(Id) > :x];
		List<AggregateResult> c = [SELECT Name FROM Account GROUP BY CUBE(Name) HAVING COUNT(Id) > 1];
		List<Account> d = [SELECT Id FROM Account WHERE FORMULA('Amount__c * 2') > :v AND Name = :name];
		List<Account> e = [SELECT Id FROM Account WHERE (FORMULA('x') = true OR Id IN (SELECT AccountId FROM Contact WHERE FORMULA('y') = :v))];
		List<Account> f = [SELECT Id FROM Account WHERE Name = :name SET OPTIONS :opts];
		List<SObject> h = [SELECT Id FROM KnowledgeArticleVersion WITH DATA CATEGORY Geography__c AT (usa__c, uk__c) AND Product__c ABOVE All__c];
		List<Account> i = [SELECT Id FROM Account WHERE Name = :name GROUP BY Name HAVING COUNT(Id) > :x];
	}
}
