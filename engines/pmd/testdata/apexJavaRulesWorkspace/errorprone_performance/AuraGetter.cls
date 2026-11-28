public with sharing class AuraGetter {
    @AuraEnabled
    public String privateGet { private get; set; }

    @AuraEnabled
    public Integer protectedGet { protected get; public set; }

    @AuraEnabled
    public String publicGet { get; private set; }

    public String notAura { private get; set; }

    @AuraEnabled
    public String bothPrivate { private get { return 'x'; } private set; }
}
