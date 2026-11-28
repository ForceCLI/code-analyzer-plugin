public abstract with sharing class AbstractKey implements IKey {
    public Boolean equals(Object other) {
        return other instanceof AbstractKey;
    }

    public Integer hashCode() {
        return 1;
    }

    public String key() {
        return 'k';
    }
}
