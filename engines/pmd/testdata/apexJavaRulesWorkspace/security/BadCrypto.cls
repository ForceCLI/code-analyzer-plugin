public class BadCrypto {
    Blob fieldKey = Blob.valueOf('0000000000000000');
    public Blob encryptIt(Blob data) {
        Blob iv = Blob.valueOf('1111111111111111');
        Blob computed = Crypto.generateAesKey(128);
        Blob a = Crypto.encrypt('AES128', fieldKey, iv, data);
        Blob b = Crypto.decrypt('AES128', Blob.valueOf('2222222222222222'), computed, data);
        Blob c = Crypto.encryptWithManagedIV('AES128', Blob.valueOf('3333333333333333'), data);
        Blob d = Crypto.decryptWithManagedIV('AES128', computed, data);
        Blob e = crypto.ENCRYPT('AES128', iv, iv, data); // NOPMD
        return a;
    }
    @IsTest
    class Inner {
        void t() { Crypto.encrypt('AES128', Blob.valueOf('x'), Blob.valueOf('y'), null); }
    }
}
