package com.example.pmd;

import net.sourceforge.pmd.lang.apex.ast.ASTVariableDeclaration;
import net.sourceforge.pmd.lang.apex.rule.AbstractApexRule;
import net.sourceforge.pmd.properties.PropertyDescriptor;
import net.sourceforge.pmd.properties.PropertyFactory;

/**
 * Reports each variable declaration whose name is the value of the
 * variableName property. It is a Java rule class in a jar of
 * java_classpath_entries, which the Go port lists but cannot run.
 */
public class NamedVariableRule extends AbstractApexRule {
    private static final PropertyDescriptor<String> VARIABLE_NAME =
        PropertyFactory.stringProperty("variableName")
                       .desc("The variable name to report")
                       .defaultValue("foo")
                       .build();

    public NamedVariableRule() {
        definePropertyDescriptor(VARIABLE_NAME);
    }

    @Override
    public Object visit(ASTVariableDeclaration node, Object data) {
        if (node.getImage().equals(getProperty(VARIABLE_NAME))) {
            asCtx(data).addViolation(node, node.getImage());
        }
        return data;
    }
}
