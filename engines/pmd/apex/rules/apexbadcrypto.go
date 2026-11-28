package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// apexBadCrypto is ApexBadCryptoRule (category security): a call of
// Crypto.encrypt, decrypt, encryptWithManagedIV or decryptWithManagedIV
// whose key or initialization vector is Blob.valueOf of a string literal,
// written in the call or assigned to a variable or field of the class.
type apexBadCrypto struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.security.ApexBadCryptoRule",
		New:   func(Properties) (Rule, error) { return apexBadCrypto{}, nil },
	})
}

func (apexBadCrypto) Apply(root *apex.Node, ctx *Context) {
	for _, class := range userClasses(root) {
		if isTestMethodOrClass(class) {
			continue
		}
		// potentiallyStaticBlob: the variables and fields of the class
		// initialized with Blob.valueOf(...).
		staticBlobs := map[string]bool{}
		findSafe := func(v *apex.Node) {
			call := v.FirstChild("MethodCallExpression")
			if call != nil && isMethodNameOf(call, "Blob", "valueOf") {
				if variable := v.FirstChild("VariableExpression"); variable != nil {
					staticBlobs[fqVariableName(variable)] = true
				}
			}
		}
		for _, v := range class.Descendants("FieldDeclaration") {
			findSafe(v)
		}
		for _, v := range class.Descendants("VariableDeclaration") {
			findSafe(v)
		}
		for _, call := range class.Descendants("MethodCallExpression") {
			if isMethodNameOf(call, "Crypto", "encrypt") || isMethodNameOf(call, "Crypto", "decrypt") ||
				isMethodNameOf(call, "Crypto", "encryptWithManagedIV") ||
				isMethodNameOf(call, "Crypto", "decryptWithManagedIV") {
				validateStaticIVOrKey(call, staticBlobs, ctx)
			}
		}
	}
}

// validateStaticIVOrKey checks the key and initialization vector of a
// call by its number of children: the reference and four arguments for
// encrypt(algorithm, key, iv, data), the reference and three arguments
// for encryptWithManagedIV(algorithm, key, data).
func validateStaticIVOrKey(call *apex.Node, staticBlobs map[string]bool, ctx *Context) {
	switch call.NumChildren() {
	case 5:
		reportIfHardCoded(call.Child(3), staticBlobs, ctx)
		reportIfHardCoded(call.Child(2), staticBlobs, ctx)
	case 4:
		reportIfHardCoded(call.Child(2), staticBlobs, ctx)
	}
}

func reportIfHardCoded(arg *apex.Node, staticBlobs map[string]bool, ctx *Context) {
	switch arg.Kind {
	case "MethodCallExpression":
		if arg.NumChildren() > 1 {
			if l := arg.Child(1); isStringLiteral(l) {
				ctx.AddViolation(l)
			}
		}
	case "VariableExpression":
		if staticBlobs[fqVariableName(arg)] {
			ctx.AddViolation(arg)
		}
	}
}
