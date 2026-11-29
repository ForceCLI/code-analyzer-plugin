import java.nio.charset.StandardCharsets;
import java.nio.file.*;

import net.sourceforge.pmd.cpd.*;
import net.sourceforge.pmd.lang.*;
import net.sourceforge.pmd.lang.document.*;

// CpdTokDump prints the CPD tokens of each FILE for the language LANG (a
// CPD language id such as apex, ecmascript, typescript, xml, html,
// visualforce):
// "== FILE", then one line per token: the image with backslashes, line
// feeds, tabs and carriage returns escaped, a tab, and
// beginLine:beginColumn-endLine:endColumn; "ERROR message" when the file
// fails.  It uses the jars that code-analyzer bundles:
//
//   javac --release 11 -cp "$LIB/*" -d classes CpdTokDump.java
//   java -cp "classes:$LIB/*" CpdTokDump LANG FILE...
public class CpdTokDump {
	public static void main(String[] args) throws Exception {
		Language lang = LanguageRegistry.CPD.getLanguageById(args[0]);
		CpdLexer lexer = ((CpdCapableLanguage) lang).createCpdLexer(lang.newPropertyBundle());
		StringBuilder out = new StringBuilder();
		for (int i = 1; i < args.length; i++) {
			out.append("== ").append(args[i]).append('\n');
			try (TextFile tf = TextFile.forPath(Paths.get(args[i]), StandardCharsets.UTF_8, lang.getDefaultVersion());
				 TextDocument doc = TextDocument.create(tf)) {
				Tokens tokens = CpdLexer.tokenize(lexer, doc);
				for (TokenEntry t : tokens.getTokens()) {
					if (t.isEof()) {
						continue;
					}
					out.append(escape(t.getImage(tokens))).append('\t')
						.append(t.getBeginLine()).append(':').append(t.getBeginColumn()).append('-')
						.append(t.getEndLine()).append(':').append(t.getEndColumn()).append('\n');
				}
			} catch (Throwable e) {
				out.append("ERROR ").append(escape(String.valueOf(e.getMessage()))).append('\n');
			}
		}
		System.out.print(out);
	}

	static String escape(String s) {
		return s.replace("\\", "\\\\").replace("\n", "\\n").replace("\t", "\\t").replace("\r", "\\r");
	}
}
