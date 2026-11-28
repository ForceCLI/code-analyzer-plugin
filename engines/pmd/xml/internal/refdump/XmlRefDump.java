import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;

import net.sourceforge.pmd.lang.*;
import net.sourceforge.pmd.lang.ast.*;
import net.sourceforge.pmd.lang.ast.Parser.ParserTask;
import net.sourceforge.pmd.lang.document.*;
import net.sourceforge.pmd.lang.rule.xpath.Attribute;
import net.sourceforge.pmd.util.log.PmdReporter;

// XmlRefDump writes PMD's XML tree of files, as references for the trees
// that engines/pmd/xml builds (testdata/trees/*.pmd.txt).  It uses the PMD
// jars that code-analyzer bundles
// (@salesforce/code-analyzer-pmd-engine/dist/java-lib).
//
//   javac --release 11 -cp "$LIB/*" -d classes XmlRefDump.java
//   java -cp "classes:$LIB/*" XmlRefDump OUTDIR FILE...
//
// For each FILE (read as UTF-8, as the engine asks PMD to read it),
// OUTDIR/<name>.pmd.txt gets one line per node: its depth, XPath name,
// begin and end line:column (LOCERR when PMD cannot compute the location)
// and its XPath attributes, sorted, with \, line feeds and tabs escaped.
// A file PMD cannot parse gets one line with the exception.
public class XmlRefDump {
	public static void main(String[] args) throws Exception {
		Path outDir = Paths.get(args[0]);
		Language xml = LanguageRegistry.PMD.getLanguageById("xml");
		LanguagePropertyBundle props = xml.newPropertyBundle();
		LanguageRegistry reg = LanguageRegistry.PMD.getDependenciesOf(xml);
		try (LanguageProcessorRegistry lp = LanguageProcessorRegistry.create(reg, Collections.singletonMap(xml, props), PmdReporter.quiet())) {
			LanguageVersion lv = xml.getDefaultVersion();
			Parser parser = lp.getProcessor(xml).services().getParser();
			for (int i = 1; i < args.length; i++) {
				Path file = Paths.get(args[i]);
				String name = file.getFileName().toString().replaceAll("\\.xml$", "");
				StringBuilder out = new StringBuilder();
				try (TextFile tf = TextFile.forPath(file, StandardCharsets.UTF_8, lv);
						TextDocument doc = TextDocument.create(tf)) {
					ParserTask task = new ParserTask(doc, SemanticErrorReporter.noop(), lp);
					dump(parser.parse(task), 0, out);
				} catch (Exception e) {
					out.append("ERROR ").append(e.getClass().getSimpleName()).append(": ").append(e.getMessage()).append('\n');
				}
				Files.write(outDir.resolve(name + ".pmd.txt"), out.toString().getBytes(StandardCharsets.UTF_8));
			}
		}
	}

	static String escape(String s) {
		return s.replace("\\", "\\\\").replace("\n", "\\n").replace("\t", "\\t");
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
			attrs.add(a.getName() + "=" + escape(String.valueOf(a.getValue())));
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
