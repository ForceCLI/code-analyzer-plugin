import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;

import net.sourceforge.pmd.lang.*;
import net.sourceforge.pmd.lang.ast.*;
import net.sourceforge.pmd.lang.ast.Parser.ParserTask;
import net.sourceforge.pmd.lang.document.*;
import net.sourceforge.pmd.lang.rule.xpath.Attribute;
import net.sourceforge.pmd.util.log.PmdReporter;

// HtmlRefDump prints PMD's HTML tree of each FILE to standard output:
// "== FILE", then one line per node: depth, XPath name, begin and end
// line:column (LOCERR when PMD cannot compute them) and the XPath
// attributes (the getters sorted by name, then the element's attributes
// in jsoup's order), with \, line feeds, tabs and carriage
// returns escaped and null written as <null>. It uses the PMD jars that
// code-analyzer bundles (@salesforce/code-analyzer-pmd-engine/dist/java-lib):
//
//   javac --release 11 -cp "$LIB/*" -d classes HtmlRefDump.java
//   java -cp "classes:$LIB/*" HtmlRefDump FILE...
public class HtmlRefDump {
	public static void main(String[] args) throws Exception {
		Language html = LanguageRegistry.PMD.getLanguageById("html");
		LanguagePropertyBundle props = html.newPropertyBundle();
		LanguageRegistry reg = LanguageRegistry.PMD.getDependenciesOf(html);
		try (LanguageProcessorRegistry lp = LanguageProcessorRegistry.create(reg, Collections.singletonMap(html, props), PmdReporter.quiet())) {
			LanguageVersion lv = html.getDefaultVersion();
			Parser parser = lp.getProcessor(html).services().getParser();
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
			Object v = a.getValue();
			attrs.add(" [" + a.getName() + "=" + (v == null ? "<null>" : escape(String.valueOf(v))) + "]");
		}
		int own = n instanceof net.sourceforge.pmd.lang.html.ast.ASTHtmlElement ? ((net.sourceforge.pmd.lang.html.ast.ASTHtmlElement) n).getAttributes().size() : 0;
		List<String> getters = new ArrayList<>(attrs.subList(0, attrs.size() - own));
		Collections.sort(getters);
		for (String a : getters) {
			out.append(a);
		}
		for (String a : attrs.subList(attrs.size() - own, attrs.size())) {
			out.append(a);
		}
		out.append('\n');
		for (int i = 0; i < n.getNumChildren(); i++) {
			dump(n.getChild(i), depth + 1, out);
		}
	}
}
