import java.lang.reflect.Field;
import java.util.*;

import com.google.common.reflect.ClassPath;
import net.sourceforge.pmd.lang.visualforce.DataType;

// SObjectFields prints the data types that PMD's ObjectFieldTypes gives
// the standard fields of Salesforce's objects: for each class of
// io.github.apexdevtools.sobjecttypes (sobject-types, found on the class path
// as ObjectFieldTypes finds them), a line with the lower case object name,
// a tab, and comma separated pairs of a lower case field name and the
// name of its DataType (DataType.fromTypeName of the field's type), for
// the first field of each name, ignoring case, in getFields() order.
// Fields whose type is UNKNOWN are left out, and so are objects without
// other fields. It writes vf/sobjects.txt.gz:
//
//   javac --release 11 -cp "$LIB/*" -d classes SObjectFields.java
//   java -cp "classes:$LIB/*" SObjectFields | gzip -9n > ../../sobjects.txt.gz
public class SObjectFields {
	public static void main(String[] a) throws Exception {
		List<ClassPath.ClassInfo> classes = new ArrayList<>(ClassPath.from(ClassLoader.getSystemClassLoader())
			.getTopLevelClasses(io.github.apexdevtools.sobjecttypes.Account.class.getPackage().getName()));
		classes.sort(Comparator.comparing(c -> c.getSimpleName().toLowerCase(Locale.ROOT)));
		StringBuilder out = new StringBuilder();
		for (ClassPath.ClassInfo c : classes) {
			Set<String> seen = new HashSet<>();
			List<String> fields = new ArrayList<>();
			for (Field f : c.load().getFields()) {
				String name = f.getName().toLowerCase(Locale.ROOT);
				if (!seen.add(name)) {
					continue;
				}
				DataType t = DataType.fromTypeName(f.getType().getSimpleName());
				if (t != DataType.UNKNOWN) {
					fields.add(name + ":" + t.name());
				}
			}
			if (!fields.isEmpty()) {
				out.append(c.getSimpleName().toLowerCase(Locale.ROOT)).append('\t').append(String.join(",", fields)).append('\n');
			}
		}
		System.out.print(out);
	}
}
