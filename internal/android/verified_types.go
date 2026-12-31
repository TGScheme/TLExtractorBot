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
		usages := fieldUsages(raw, sourceParams)
		for typeName, group := range groupTypes(raw, sourceParams) {
			if len(group.failed) == 0 {
				continue
			}
			tiers := typeCandidates(group.failed, usages[typeName], knownTypes)
			name := verifiedTypeName(group.failed, typeName, sourceParams, tiers)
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

func verifiedTypeName(constructors []*types.TLConstructor, typeName string, sourceParams map[*types.TLConstructor][]types.Parameter, tiers [][]string) string {
	tried := make(map[string]bool)
	for _, tier := range tiers {
		var verified []string
		for _, candidate := range tier {
			if tried[candidate] || isPlaceholder(candidate) {
				continue
			}
			tried[candidate] = true
			if matchesAll(constructors, typeName, candidate, sourceParams) {
				verified = append(verified, candidate)
			}
		}
		switch len(verified) {
		case 0:
			continue
		case 1:
			return verified[0]
		default:
			return ""
		}
	}
	return ""
}

func matchesAll(constructors []*types.TLConstructor, typeName, candidate string, sourceParams map[*types.TLConstructor][]types.Parameter) bool {
	rename := func(name string) string {
		if name == typeName {
			return candidate
		}
		return ""
	}
	checked := 0
	for _, constructor := range constructors {
		params := mapParams(sourceParams[constructor], rename)
		if hasPlaceholder(params) {
			continue
		}
		checked++
		if !scheme.MatchesID(constructor.Predicate, candidate, params, constructor.ID) {
			return false
		}
	}
	return checked > 0
}

func typeCandidates(constructors []*types.TLConstructor, fields []fieldUsage, knownTypes map[string]bool) [][]string {
	var predicateNames, fieldNames []string
	for _, constructor := range constructors {
		namespace, words := predicateWords(constructor.Predicate)
		for start := range words {
			for end := start + 1; end <= len(words); end++ {
				name := strings.Join(words[start:end], "")
				predicateNames = append(predicateNames, namespace+name, name)
			}
		}
		for _, field := range fields {
			for _, suffix := range field.suffixes() {
				fieldNames = append(fieldNames, namespace+suffix, suffix)
				for end := 1; end <= len(words); end++ {
					prefix := joinOverlapping(words[:end], suffix)
					fieldNames = append(fieldNames, namespace+prefix, prefix)
				}
			}
		}
	}
	return [][]string{predicateNames, fieldNames, slices.Sorted(maps.Keys(knownTypes))}
}

func predicateWords(predicate string) (string, []string) {
	namespace, leaf := "", predicate
	if dot := strings.LastIndex(leaf, "."); dot >= 0 {
		namespace, leaf = leaf[:dot+1], leaf[dot+1:]
	}
	words := camelWords(leaf)
	for i := range words {
		words[i] = capitalize(words[i])
	}
	return namespace, words
}

func joinOverlapping(prefix []string, suffix string) string {
	joined := strings.Join(prefix, "")
	for overlap := len(prefix); overlap > 0; overlap-- {
		tail := strings.Join(prefix[len(prefix)-overlap:], "")
		if strings.HasPrefix(suffix, tail) {
			return strings.TrimSuffix(joined, tail) + suffix
		}
	}
	return joined + suffix
}

type fieldUsage struct {
	name   string
	vector bool
}

func (field fieldUsage) suffixes() []string {
	var words []string
	for part := range strings.SplitSeq(field.name, "_") {
		for _, word := range camelWords(part) {
			if word != "" {
				words = append(words, capitalize(word))
			}
		}
	}
	if len(words) == 0 {
		return nil
	}
	lasts := []string{words[len(words)-1]}
	if field.vector {
		lasts = append(lasts, singular(lasts[0]))
	}
	var suffixes []string
	for _, last := range lasts {
		for start := range words {
			suffixes = append(suffixes, strings.Join(words[start:len(words)-1], "")+last)
		}
	}
	return suffixes
}

func singular(word string) string {
	switch {
	case strings.HasSuffix(word, "ies"):
		return strings.TrimSuffix(word, "ies") + "y"
	case strings.HasSuffix(word, "ss"):
		return word
	}
	return strings.TrimSuffix(word, "s")
}

func capitalize(word string) string {
	if word == "" {
		return word
	}
	return strings.ToUpper(word[:1]) + word[1:]
}

func fieldUsages(raw *types.RawTLScheme, sourceParams map[*types.TLConstructor][]types.Parameter) map[string][]fieldUsage {
	usages := make(map[string][]fieldUsage)
	add := func(params []types.Parameter) {
		for _, param := range params {
			usage := fieldUsage{name: param.Name, vector: strings.Contains(param.Type, "Vector<")}
			base := BaseType(param.Type)
			if !slices.Contains(usages[base], usage) {
				usages[base] = append(usages[base], usage)
			}
		}
	}
	for _, constructor := range raw.Constructors {
		add(sourceParams[constructor])
	}
	for _, method := range raw.Methods {
		add(method.Params)
	}
	return usages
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
