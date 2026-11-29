import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;

import net.sourceforge.pmd.lang.*;
import net.sourceforge.pmd.lang.ast.*;
import net.sourceforge.pmd.lang.ast.Parser.ParserTask;
import net.sourceforge.pmd.lang.document.*;
import net.sourceforge.pmd.lang.rule.xpath.Attribute;
import net.sourceforge.pmd.util.log.PmdReporter;

// JsRefDump prints PMD's ECMAScript tree of each FILE to standard output:
// "== FILE", then one line per node: depth, XPath name, begin and end
// line:column (LOCERR when PMD cannot compute them) and the XPath
// attributes, sorted, with \, line feeds, tabs and carriage returns
// escaped and null written as <null>. With -Dnojsdoc=true the JsDoc
// attribute is left out. It uses the PMD jars that code-analyzer bundles
// (@salesforce/code-analyzer-pmd-engine/dist/java-lib):
//
//   javac --release 11 -cp "$LIB/*" -d classes JsRefDump.java
//   java -Xss8m -cp "classes:$LIB/*" JsRefDump FILE...
public class JsRefDump {
	public static void main(String[] args) throws Exception {
		Language js = LanguageRegistry.PMD.getLanguageById("ecmascript");
		LanguagePropertyBundle props = js.newPropertyBundle();
		LanguageRegistry reg = LanguageRegistry.PMD.getDependenciesOf(js);
		try (LanguageProcessorRegistry lp = LanguageProcessorRegistry.create(reg, Collections.singletonMap(js, props), PmdReporter.quiet())) {
			LanguageVersion lv = js.getDefaultVersion();
			Parser parser = lp.getProcessor(js).services().getParser();
			for (String a : args) {
				Path file = Paths.get(a);
				StringBuilder out = new StringBuilder("== " + a + "\n");
				try (TextFile tf = TextFile.forPath(file, StandardCharsets.UTF_8, lv);
						TextDocument doc = TextDocument.create(tf)) {
					ParserTask task = new ParserTask(doc, SemanticErrorReporter.noop(), lp);
					dump(parser.parse(task), 0, out);
				} catch (Throwable e) {
					out.append("ERROR ").append(e.getClass().getSimpleName()).append(": ").append(e.getMessage()).append('\n');
				}
				System.out.print(out);
			}
		}
	}

	static String escape(String s) {
		return s.replace("\\", "\\\\").replace("\n", "\\n").replace("\t", "\\t").replace("\r", "\\r");
	}

	static void dump(Node n, int depth, StringBuilder out) {
		out.append(depth).append(' ').append(n.getXPathNodeName()).append(' ');
		try {
			FileLocation l = n.getReportLocation();
			out.append(l.getStartLine()).append(':').append(l.getStartColumn()).append('-').append(l.getEndLine()).append(':').append(l.getEndColumn());
		} catch (Exception e) {
			out.append("LOCERR");
		}
		List<String> attrs = new ArrayList<>();
		Iterator<Attribute> it = n.getXPathAttributesIterator();
		while (it.hasNext()) {
			Attribute a = it.next();
			if (a.getName().equals("JsDoc") && Boolean.getBoolean("nojsdoc")) {
				continue;
			}
			Object v = a.getValue();
			attrs.add(a.getName() + "=" + (v == null ? "<null>" : escape(String.valueOf(v))));
		}
		Collections.sort(attrs);
		for (String a : attrs) {
			out.append(" [").append(a).append(']');
		}
		out.append('\n');
		for (int i = 0; i < n.getNumChildren(); i++) {
			dump(n.getChild(i), depth + 1, out);
		}
	}
}
