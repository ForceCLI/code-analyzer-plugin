public class CognitiveNested {
    public class Inner {
        public void deep(Integer a, Integer b) {
            if (a > 0) {
                for (Integer i = 0; i < a; i++) {
                    if (b > 0 && a > 1 || b < 2) {
                        while (b > 0) {
                            if (a == b) {
                                b--;
                            } else if (a > b) {
                                b -= 2;
                            } else {
                                try {
                                    b = a > 3 ? 1 : 2;
                                } catch (Exception e) {
                                    if (!(a > 1 && b > 1)) {
                                        deep(a - 1, b);
                                    }
                                }
                            }
                        }
                    }
                }
            }
            switch on a {
                when 1 {
                    do {
                        b++;
                    } while (b < 10 && a > 0);
                }
                when else {
                    for (Integer x : new List<Integer>{ 1, 2 }) {
                        if (x > 1) {
                            if (x > 2) {
                                if (x > 3) {
                                    b = x;
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
