public class GrammarSoslClauses {
	void m(String division, Boolean correct, String term) {
		List<List<SObject>> a = [FIND 'x' IN ALL FIELDS RETURNING Account WITH HIGHLIGHT];
		List<List<SObject>> b = [FIND 'x' RETURNING Account(Name WHERE Name = :term) WITH DIVISION = :division WITH SPELL_CORRECTION = :correct LIMIT 5];
		List<List<SObject>> c = [FIND :term RETURNING Account WITH SPELL_CORRECTION = false];
		List<List<SObject>> d = [FIND 'x' RETURNING KnowledgeArticleVersion WITH DATA CATEGORY Geography__c AT (Asia__c, Europe__c) AND Product__c BELOW All__c];
		List<List<SObject>> e = [FIND 'x' RETURNING Account WITH NETWORK IN ('a', '''
b''')];
		List<List<SObject>> f = [FIND 'x' RETURNING Account WITH DIVISION = 'Global' WITH HIGHLIGHT];
	}
}
