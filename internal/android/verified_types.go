package android

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/Laky-64/gologging"
	"github.com/TGScheme/TLExtractorBot/internal/consts"
	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme"
	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
)

var builtinTypes = map[string]bool{
	"int": true, "long": true, "double": true, "string": true, "bytes": true,
	"true": true, "#": true, "Bool": true, "X": true, "!X": true, "Object": true,
}

func IsBuiltinType(name string) bool {
	return builtinTypes[name]
}

func BaseType(value string) string {
	var base string
	mapTypeName(value, func(name string) string {
		base = name
		return ""
	})
	return base
}

func resolveTypes(raw *types.RawTLScheme, sourceParams map[*types.TLConstructor][]types.Parameter, knownTypes map[string]bool) {
	for resolveUnverifiedTypes(raw, sourceParams, knownTypes) || resolveNarrowedTypes(raw, sourceParams) {
	}
	for _, constructor := range raw.Constructors {
		if isPlaceholder(constructor.Type) {
			gologging.Warn(fmt.Sprintf("android: no type name matches the constructor id of %s", constructor.Predicate))
		}
	}
}

func isPlaceholder(name string) bool {
	return strings.HasPrefix(name, consts.ObfuscatedTypePrefix)
}

func resolveUnverifiedTypes(raw *types.RawTLScheme, sourceParams map[*types.TLConstructor][]types.Parameter, knownTypes map[string]bool) bool {
	changed := false
	for {
		renamed := make(map[string]string)
		moved := 0
		for typeName, group := range groupTypes(raw, sourceParams) {
			if len(group.failed) == 0 {
				continue
			}
			name := verifiedTypeName(group.failed, typeName, sourceParams, knownTypes)
			if name == "" {
				continue
			}
			if len(group.verified) == 0 {
				renamed[typeName] = name
				continue
			}
			for _, constructor := range group.failed {
				constructor.Type = name
				moved++
			}
		}
		if len(renamed) == 0 && moved == 0 {
			return changed
		}
		changed = true
		replaceTypes(raw, sourceParams, func(name string) string { return renamed[name] })
	}
}

func resolveNarrowedTypes(raw *types.RawTLScheme, sourceParams map[*types.TLConstructor][]types.Parameter) bool {
	declared := make(map[string]bool, len(raw.Constructors))
	byPredicate := make(map[string]string, len(raw.Constructors))
	for _, group := range groupTypes(raw, sourceParams) {
		for _, constructor := range append(group.verified, group.failed...) {
			declared[constructor.Type] = true
		}
		for _, constructor := range group.verified {
			if previous, ok := byPredicate[constructor.Predicate]; ok && previous != constructor.Type {
				byPredicate[constructor.Predicate] = ""
				continue
			}
			byPredicate[constructor.Predicate] = constructor.Type
		}
	}
	changed := false
	replaceTypes(raw, sourceParams, func(name string) string {
		if declared[name] || builtinTypes[name] {
			return ""
		}
		typeName := byPredicate[name]
		if typeName == "" {
			typeName = byPredicate[lowerLeaf(name)]
		}
		changed = changed || typeName != ""
		return typeName
	})
	return changed
}

type typeGroup struct {
	verified []*types.TLConstructor
	failed   []*types.TLConstructor
}

func groupTypes(raw *types.RawTLScheme, sourceParams map[*types.TLConstructor][]types.Parameter) map[string]*typeGroup {
	groups := make(map[string]*typeGroup)
	for _, constructor := range raw.Constructors {
		group := groups[constructor.Type]
		if group == nil {
			group = &typeGroup{}
			groups[constructor.Type] = group
		}
		params := sourceParams[constructor]
		switch {
		case hasPlaceholder(params):
		case !isPlaceholder(constructor.Type) && scheme.MatchesID(constructor.Predicate, constructor.Type, params, constructor.ID):
			group.verified = append(group.verified, constructor)
		default:
			group.failed = append(group.failed, constructor)
		}
	}
	return groups
}

func verifiedTypeName(constructors []*types.TLConstructor, typeName string, sourceParams map[*types.TLConstructor][]types.Parameter, knownTypes map[string]bool) string {
	var verified []string
	for _, candidate := range typeCandidates(constructors, knownTypes) {
		rename := func(name string) string {
			if name == typeName {
				return candidate
			}
			return ""
		}
		checked := 0
		matches := true
		for _, constructor := range constructors {
			params := mapParams(sourceParams[constructor], rename)
			if hasPlaceholder(params) {
				continue
			}
			checked++
			if !scheme.MatchesID(constructor.Predicate, candidate, params, constructor.ID) {
				matches = false
				break
			}
		}
		if matches && checked > 0 {
			verified = append(verified, candidate)
		}
	}
	if len(verified) != 1 {
		return ""
	}
	return verified[0]
}

func typeCandidates(constructors []*types.TLConstructor, knownTypes map[string]bool) []string {
	seen := make(map[string]bool)
	var candidates []string
	for _, name := range slices.Sorted(maps.Keys(knownTypes)) {
		if !isPlaceholder(name) && !seen[name] {
			seen[name] = true
			candidates = append(candidates, name)
		}
	}
	for _, constructor := range constructors {
		namespace, leaf := "", constructor.Predicate
		if dot := strings.LastIndex(leaf, "."); dot >= 0 {
			namespace, leaf = leaf[:dot+1], leaf[dot+1:]
		}
		words := camelWords(leaf)
		for start := range words {
			for end := start + 1; end <= len(words); end++ {
				name := strings.Join(words[start:end], "")
				name = strings.ToUpper(name[:1]) + name[1:]
				for _, candidate := range []string{namespace + name, name} {
					if !seen[candidate] {
						seen[candidate] = true
						candidates = append(candidates, candidate)
					}
				}
			}
		}
	}
	return candidates
}

func camelWords(name string) []string {
	var words []string
	start := 0
	runes := []rune(name)
	for i := 1; i < len(runes); i++ {
		if unicode.IsUpper(runes[i]) && !unicode.IsUpper(runes[i-1]) {
			words = append(words, string(runes[start:i]))
			start = i
		}
	}
	return append(words, string(runes[start:]))
}

func mapParams(params []types.Parameter, resolve func(string) string) []types.Parameter {
	mapped := slices.Clone(params)
	for i := range mapped {
		mapped[i].Type = mapTypeName(mapped[i].Type, resolve)
	}
	return mapped
}

func hasPlaceholder(params []types.Parameter) bool {
	return slices.ContainsFunc(params, func(param types.Parameter) bool { return isPlaceholder(BaseType(param.Type)) })
}

func replaceTypes(raw *types.RawTLScheme, sourceParams map[*types.TLConstructor][]types.Parameter, resolve func(string) string) {
	apply := func(base *types.TLBase) {
		base.Type = mapTypeName(base.Type, resolve)
		base.Params = mapParams(base.Params, resolve)
	}
	for _, constructor := range raw.Constructors {
		apply(&constructor.TLBase)
	}
	for _, method := range raw.Methods {
		apply(&method.TLBase)
	}
	for _, constructor := range slices.Collect(maps.Keys(sourceParams)) {
		sourceParams[constructor] = mapParams(sourceParams[constructor], resolve)
	}
}
