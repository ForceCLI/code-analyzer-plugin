import java.io.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;

import net.sourceforge.pmd.lang.*;
import net.sourceforge.pmd.lang.ast.*;
import net.sourceforge.pmd.lang.ast.Parser.ParserTask;
import net.sourceforge.pmd.lang.document.*;
import net.sourceforge.pmd.properties.*;
import net.sourceforge.pmd.util.treeexport.*;
import net.sourceforge.pmd.util.log.PmdReporter;

// RefDump writes PMD's own dumps of Apex files, as references for astdump's
// output. It uses the PMD jars that code-analyzer bundles
// (@salesforce/code-analyzer-pmd-engine/dist/java-lib).
//
//   javac --release 11 -cp "$LIB/*" -d classes RefDump.java
//   java -cp "classes:$LIB/*" RefDump OUTDIR LISTFILE
//
// LISTFILE has the format astdump reads: a source path and an output name
// per line, separated by a tab. For each file RefDump writes OUTDIR/NAME.xml
// (the XML renderer with default settings, which is what
// "sf code-analyzer ast-dump --format xml" prints without its final newline),
// OUTDIR/NAME.pos.xml (renderCommonAttributes=true, which adds BeginLine,
// BeginColumn, EndLine and EndColumn), or OUTDIR/NAME.err if PMD fails.
public class RefDump {
	public static void main(String[] args) throws Exception {
		Path outDir = Paths.get(args[0]);
		List<String> lines = Files.readAllLines(Paths.get(args[1]), StandardCharsets.UTF_8);
		Language apex = LanguageRegistry.PMD.getLanguageById("apex");
		TreeRendererDescriptor desc = TreeRenderers.findById("xml");
		PropertySource plain = desc.newPropertyBundle();
		PropertySource common = desc.newPropertyBundle();
		common.setProperty((PropertyDescriptor<Boolean>) common.getPropertyDescriptor("renderCommonAttributes"), true);
		TreeRenderer plainR = desc.produceRenderer(plain);
		TreeRenderer commonR = desc.produceRenderer(common);
		LanguagePropertyBundle langProps = apex.newPropertyBundle();
		LanguageRegistry reg = LanguageRegistry.PMD.getDependenciesOf(apex);
		try (LanguageProcessorRegistry lp = LanguageProcessorRegistry.create(reg, Collections.singletonMap(apex, langProps), PmdReporter.quiet())) {
			LanguageVersion lv = apex.getDefaultVersion();
			Parser parser = lp.getProcessor(apex).services().getParser();
			for (String line : lines) {
				if (line.isEmpty()) continue;
				String[] parts = line.split("\t");
				Path file = Paths.get(parts[0]);
				String name = parts[1];
				try (TextFile tf = TextFile.forPath(file, StandardCharsets.UTF_8, lv);
						TextDocument doc = TextDocument.create(tf)) {
					ParserTask task = new ParserTask(doc, SemanticErrorReporter.noop(), lp);
					RootNode root = parser.parse(task);
					StringBuilder a = new StringBuilder();
					plainR.renderSubtree(root, a);
					StringBuilder b = new StringBuilder();
					commonR.renderSubtree(root, b);
					Files.write(outDir.resolve(name + ".xml"), a.toString().getBytes(StandardCharsets.UTF_8));
					Files.write(outDir.resolve(name + ".pos.xml"), b.toString().getBytes(StandardCharsets.UTF_8));
				} catch (Throwable e) {
					Files.write(outDir.resolve(name + ".err"), (e.getClass().getName() + ": " + e.getMessage()).getBytes(StandardCharsets.UTF_8));
				}
			}
		}
	}
}
