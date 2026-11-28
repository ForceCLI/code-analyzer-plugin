public class DeepIfs {
    public void check(Integer a) {
        if (a > 0) {
            if (a > 1) {
                if (a > 2) {
                    if (a > 3) {
                        a = 4;
                    }
                }
            } else if (a == 1) {
                if (a > 5) {
                    a = 6;
                }
            }
        }
    }
}
