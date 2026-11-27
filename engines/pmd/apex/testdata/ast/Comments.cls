/**/
/** first */ /** second */
public class Comments {
	/***/
	public Integer x; //NOPMD
	// nopmd lower
	/** for method */
	@IsTest
	static void m() {
		try { } catch (Exception e) { // comment
		}
		try { } catch (Exception e) {
			/* block */
		}
		try { } catch (Exception e) {}
		// NOPMD   spaced message  
	}
	/** prop */
	public String p { get; set; }
	/** inner */
	class Inner { /** innerfield */ Integer f; }
	/** trailing */
}
