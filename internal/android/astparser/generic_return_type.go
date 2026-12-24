package astparser

import (
	"strings"

	javaTypes "github.com/TGScheme/TLExtractorBot/internal/java/types"
)

func genericReturnType(argument string) string {
	argument = strings.TrimSpace(argument)
	if argument == "" {
		return ""
	}
	if inner, ok := strings.CutPrefix(argument, "Vector<"); ok {
		if elem := genericReturnType(strings.TrimSuffix(inner, ">")); elem != "" {
			return "Vector<" + elem + ">"
		}
		return ""
	}
	switch argument {
	case "Vector.Int":
		return "int"
	case "Vector.Long":
		return "long"
	case "Vector.Strings":
		return "string"
	}
	if strings.Contains(argument, ".") {
		name, _ := FixTypeName(argument, "", false)
		return name
	}
	return astTypeToScheme(&javaTypes.AstVar{Type: argument})
}
