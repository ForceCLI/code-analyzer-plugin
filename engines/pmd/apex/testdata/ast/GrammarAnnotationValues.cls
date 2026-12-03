@IsTest(SeeAllData=true IsParallel=false)
public class GrammarAnnotationValues {
	@AuraEnabled(cacheable=true)
	public static void a() {}
	@SuppressWarnings('PMD.Foo')
	public static void b() {}
	@IsTest(critical=true testFor='ApexClass:Foo')
	static void c() {}
	@ReadOnly
	@RemoteAction
	public static Integer d() { return 1; }
	@JsonAccess(serializable='always', deserializable='never')
	public class Inner {}
	@Deprecated(1)
	public static void e() {}
	@Foo(x=1.5 y=2L z=null)
	public static void f() {}
}
