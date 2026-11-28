public with sharing class EqualsHash {
    public Boolean equals(Object o) {
        return false;
    }

    public class OnlyHash {
        public Integer hashCode() {
            return 1;
        }
    }

    public class Both {
        public Boolean EQUALS(Object o) {
            return true;
        }

        public Integer HashCode() {
            return 2;
        }
    }

    public class OtherEquals {
        public Boolean equals(OtherEquals o) {
            return false;
        }

        public Integer hashCode(Integer seed) {
            return seed;
        }
    }
}
