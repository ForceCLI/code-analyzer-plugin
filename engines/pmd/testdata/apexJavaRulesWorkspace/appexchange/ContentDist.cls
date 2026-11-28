public with sharing class ContentDist {
    public void hasAccess() {
        if (Schema.SObjectType.ContentDistribution.isCreateable()) {
            System.debug('create');
        }
        Boolean b = !Schema.SObjectType.ContentDistribution.isDeletable();
        System.assert(Schema.SObjectType.ContentDistribution.isAccessible());
        b = schema.sobjecttype.contentdistribution.isupdateable();
        b = Schema.SObjectType.Account.isCreateable();
    }
}
