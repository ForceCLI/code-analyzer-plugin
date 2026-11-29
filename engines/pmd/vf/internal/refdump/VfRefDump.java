import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;

import net.sourceforge.pmd.lang.*;
import net.sourceforge.pmd.lang.ast.*;
import net.sourceforge.pmd.lang.ast.Parser.ParserTask;
import net.sourceforge.pmd.lang.ast.impl.javacc.*;
import net.sourceforge.pmd.lang.document.*;
import net.sourceforge.pmd.lang.rule.xpath.Attribute;
import net.sourceforge.pmd.lang.visualforce.ast.VfTokenKinds;
import net.sourceforge.pmd.util.log.PmdReporter;

// VfRefDump prints what PMD makes of Visualforce sources. MODE is one of
//
//   tree       the tree: one line per node with its depth, XPath name,
//              begin and end line:column and its XPath attributes sorted
//              by name; "ERROR Class: message" when the source does not
//              parse
//   ptokens    the tokens of the parse, from the first token of the root
//              node to EOF: kind, image and begin-end, each special token
//              before its token, marked "special"
//   tokens     the tokens of the token manager alone, as VfCpdLexer reads
//              them but without Java escape translation
//   cpdtokens  the same with Java escape translation (VfCpdLexer)
//
// With a MODE ending in "-lines", each line of each FILE is a source, with
// \n, \r, \t, \\ and \\u escapes (a backslash, u and four hex digits), and
// the output for line N starts with
// "== N"; the sources are given the path /nonexistent/pages/Line.page.
// Otherwise each FILE is a source, after a line "== FILE".
//
// Strings are written with \, line feeds, tabs and carriage returns
// escaped, and null as <null>. The type resolution of the tree reads the
// Apex classes and objects next to the file, as in a run of PMD; the
// environment variables PMD_VISUALFORCE_APEX_DIRECTORIES and
// PMD_VISUALFORCE_OBJECTS_DIRECTORIES apply. It uses the PMD jars that
// code-analyzer bundles (@salesforce/code-analyzer-pmd-engine/dist/java-lib):
//
//   javac --release 11 -cp "$LIB/*" -d classes VfRefDump.java
//   java -cp "classes:$LIB/*" VfRefDump MODE FILE...
public class VfRefDump {
	static Language vf = LanguageRegistry.PMD.getLanguageById("visualforce");
	static LanguageVersion lv = vf.getDefaultVersion();

	public static void main(String[] args) throws Exception {
		String mode = args[0];
		boolean lines = mode.endsWith("-lines");
		if (lines) {
			mode = mode.substring(0, mode.length() - "-lines".length());
		}
		LanguagePropertyBundle props = vf.newPropertyBundle();
		LanguageRegistry reg = LanguageRegistry.PMD.getDependenciesOf(vf);
		try (LanguageProcessorRegistry lp = LanguageProcessorRegistry.create(reg, Collections.singletonMap(vf, props), PmdReporter.quiet())) {
			Parser parser = lp.getProcessor(vf).services().getParser();
			for (int i = 1; i < args.length; i++) {
				if (!lines) {
					Path file = Paths.get(args[i]).toAbsolutePath();
					StringBuilder out = new StringBuilder("== " + args[i] + "\n");
					try (TextFile tf = TextFile.forPath(file, StandardCharsets.UTF_8, lv);
							TextDocument doc = TextDocument.create(tf)) {
						process(mode, doc, parser, lp, out);
					} catch (Throwable e) {
						error(e, out);
					}
					System.out.print(out);
					continue;
				}
				int n = 0;
				for (String line : Files.readAllLines(Paths.get(args[i]), StandardCharsets.UTF_8)) {
					n++;
					StringBuilder out = new StringBuilder("== " + n + "\n");
					try (TextDocument doc = TextDocument.readOnlyString(unescape(line), FileId.fromPathLikeString("/nonexistent/pages/Line.page"), lv)) {
						process(mode, doc, parser, lp, out);
					} catch (Throwable e) {
						error(e, out);
					}
					System.out.print(out);
				}
			}
		}
	}

	static void error(Throwable e, StringBuilder out) {
		out.append("ERROR ").append(e.getClass().getSimpleName()).append(": ").append(escape(String.valueOf(e.getMessage()))).append('\n');
	}

	static void process(String mode, TextDocument doc, Parser parser, LanguageProcessorRegistry lp, StringBuilder out) throws Exception {
		if (mode.equals("tokens") || mode.equals("cpdtokens")) {
			JavaccTokenDocument.TokenDocumentBehavior behavior = new JavaccTokenDocument.TokenDocumentBehavior(VfTokenKinds.TOKEN_NAMES) {
				@Override
				public TextDocument translate(TextDocument text) throws MalformedSourceException {
					return mode.equals("cpdtokens") ? new JavaEscapeTranslator(text).translateDocument() : text;
				}
			};
			TokenManager<JavaccToken> tm = VfTokenKinds.newTokenManager(CharStream.create(doc, behavior));
			for (;;) {
				JavaccToken t = tm.getNextToken();
				specials(t, out);
				token(t, "", out);
				if (t.isEof()) {
					return;
				}
			}
		}
		ParserTask task = new ParserTask(doc, SemanticErrorReporter.noop(), lp);
		RootNode root = parser.parse(task);
		if (mode.equals("tree")) {
			dump(root, 0, out);
			return;
		}
		for (JavaccToken t = ((JjtreeNode<?>) root).getFirstToken(); ; t = t.next) {
			specials(t, out);
			token(t, "", out);
			if (t.isEof()) {
				return;
			}
		}
	}

	static String unescape(String s) {
		StringBuilder b = new StringBuilder();
		for (int i = 0; i < s.length(); i++) {
			char c = s.charAt(i);
			if (c != '\\' || i + 1 == s.length()) {
				b.append(c);
				continue;
			}
			char d = s.charAt(++i);
			switch (d) {
			case 'n':
				b.append('\n');
				break;
			case 'r':
				b.append('\r');
				break;
			case 't':
				b.append('\t');
				break;
			case 'u':
				b.append((char) Integer.parseInt(s.substring(i + 1, i + 5), 16));
				i += 4;
				break;
			default:
				b.append(d);
			}
		}
		return b.toString();
	}

	static void specials(JavaccToken t, StringBuilder out) {
		List<JavaccToken> sp = new ArrayList<>();
		for (JavaccToken s = t.specialToken; s != null; s = s.specialToken) {
			sp.add(s);
		}
		Collections.reverse(sp);
		for (JavaccToken s : sp) {
			token(s, "special ", out);
		}
	}

	static void token(JavaccToken t, String prefix, StringBuilder out) {
		FileLocation l = t.getReportLocation();
		out.append(prefix).append(t.getDocument().describeKind(t.kind)).append('\t').append(escape(t.getImage())).append('\t')
			.append(l.getStartLine()).append(':').append(l.getStartColumn()).append('-')
			.append(l.getEndLine()).append(':').append(l.getEndColumn()).append('\n');
	}

	static String escape(String s) {
		return s.replace("\\", "\\\\").replace("\n", "\\n").replace("\t", "\\t").replace("\r", "\\r");
	}

	static void dump(Node n, int depth, StringBuilder out) {
		out.append(depth).append(' ').append(n.getXPathNodeName()).append(' ');
		FileLocation l = n.getReportLocation();
		out.append(l.getStartLine()).append(':').append(l.getStartColumn()).append('-').append(l.getEndLine()).append(':').append(l.getEndColumn());
		List<String> attrs = new ArrayList<>();
		Iterator<Attribute> it = n.getXPathAttributesIterator();
		while (it.hasNext()) {
			Attribute a = it.next();
			Object v = a.getValue();
			attrs.add(" [" + a.getName() + "=" + (v == null ? "<null>" : escape(String.valueOf(v))) + "]");
		}
		Collections.sort(attrs);
		for (String a : attrs) {
			out.append(a);
		}
		out.append('\n');
		for (int i = 0; i < n.getNumChildren(); i++) {
			dump(n.getChild(i), depth + 1, out);
		}
	}
}
