public class Literals2 {
	Double a = 1.5d, b = 12345678.5d, c = 0.0001d, d = 100.0D, e2 = .5d;
	Decimal f = 0.0000001, g = 1.50, h = 0.00000010, i = 123.456, j = .5, k = 0.0000000;
	Long l = 007L, m = 9223372036854775807L;
	Integer n = 0010, o = 2147483647;
	Boolean p = True, q = FALSE;
	String r = 'it\'s', s = '';
	Object t = null;
	Map<String, Integer> u = new Map<String, Integer>{'a' => 1, 'b' => 2};
	@SuppressWarnings('PMD.Foo, PMD.Bar') Integer v;
	@Deprecated @namespaceAccessible @MyAnnot(x=1 y='z') Integer w;
}
