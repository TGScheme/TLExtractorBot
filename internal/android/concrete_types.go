package android

import (
	"strings"

	"github.com/TGScheme/TLExtractorBot/internal/android/astparser"
	schemeTypes "github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
)

func isConcreteName(name string) bool {
	leaf := name[strings.LastIndex(name, ".")+1:]
	return leaf != "" && leaf[0] >= 'a' && leaf[0] <= 'z'
}

func mapResult(result string, resolve func(string) string) string {
	if inner, ok := strings.CutPrefix(result, "Vector<"); ok && strings.HasSuffix(inner, ">") {
		return "Vector<" + mapResult(strings.TrimSuffix(inner, ">"), resolve) + ">"
	}
	if !isConcreteName(result) {
		return result
	}
	if resolved := resolve(result); resolved != "" {
		return resolved
	}
	return result
}

func addConcreteName(concreteNames map[string]string, className, parent, predicate string) {
	for _, hint := range []string{parent, ""} {
		name, _ := astparser.FixTypeName(className, hint, false)
		if previous, ok := concreteNames[name]; ok && previous != predicate {
			concreteNames[name] = ""
			continue
		}
		concreteNames[name] = predicate
	}
}

func resolveConcreteName(concreteNames map[string]string, result string) string {
	return mapResult(result, func(name string) string { return concreteNames[name] })
}

func resolvePredicateResults(scheme *schemeTypes.TLScheme) {
	types := make(map[string]string, len(scheme.Constructors))
	for _, constructor := range scheme.Constructors {
		types[constructor.Predicate] = constructor.Type
	}
	for _, method := range scheme.Methods {
		method.SetResult(mapResult(method.Result(), func(name string) string { return types[name] }))
	}
}
