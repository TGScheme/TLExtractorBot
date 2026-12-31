package android

import (
	"fmt"
	"github.com/TGScheme/TLExtractorBot/internal/android/astparser"
	"github.com/TGScheme/TLExtractorBot/internal/consts"
	"github.com/TGScheme/TLExtractorBot/internal/java"
	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func isOldLayer(className string) bool {
	for _, rgx := range consts.OldLayers {
		if rgx.MatchString(className) {
			return true
		}
	}
	return false
}

var (
	trailingDigitsRgx = regexp.MustCompile(`[0-9]+$`)
	layerSuffixRgx    = regexp.MustCompile(`_layer[0-9]+$`)
)

func isOldDigitVersion(className string, allNames map[string]bool) bool {
	if !consts.DigitVersionRgx.MatchString(className) {
		return false
	}
	base := trailingDigitsRgx.ReplaceAllString(className, "")
	return allNames[base]
}

func isPlaceholderID(value string) bool {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return false
	}
	id := uint32(n)
	b0, b1, b2 := id>>24, (id>>16)&0xff, (id>>8)&0xff
	return b0 == b1 && b1 == b2
}

func lowerLeaf(name string) string {
	dot := strings.LastIndex(name, ".")
	leaf := name[dot+1:]
	if leaf == "" {
		return name
	}
	return name[:dot+1] + strings.ToLower(leaf[0:1]) + leaf[1:]
}

func extractRawScheme(workDir string, knownTypes map[string]bool) (*types.RawTLScheme, Coverage, error) {
	classes, language, obfuscated, err := java.GetClasses(workDir)
	if err != nil {
		return nil, CoverageFull, err
	}

	layer, err := extractLayer(workDir)
	if err != nil {
		return nil, CoverageFull, err
	}
	var scheme types.RawTLScheme
	scheme.Layer = layer
	concreteNames := make(map[string]string)
	sourceNames := make(map[*types.TLConstructor][]types.Parameter)

	allNames := make(map[string]bool)
	for _, parentClasses := range classes {
		for className := range parentClasses {
			allNames[className] = true
		}
	}

	for _, parent := range slices.Sorted(maps.Keys(classes)) {
		parentClasses := classes[parent]
		for _, className := range slices.Sorted(maps.Keys(parentClasses)) {
			astClass := parentClasses[className]
			bareType := false
			if astClass.ExtendsName == "TLObject" {
				_, oldMethod := astClass.Functions["deserializeResponse"]
				_, newMethod := astClass.Functions["deserializeResponseT"]
				_, hasCtor := astClass.Vars["constructor"]
				_, hasSerialize := astClass.Functions["serializeToStream"]
				if !oldMethod && !newMethod {
					if hasCtor && hasSerialize {
						bareType = true
					} else {
						continue
					}
				}
			}
			if isOldLayer(className) || isOldDigitVersion(className, allNames) ||
				isPlaceholderID(astClass.Vars["constructor"].Value) {
				continue
			}

			parsed, err := astparser.Parse(astClass, language)
			if err != nil {
				return nil, CoverageFull, fmt.Errorf("error in %s: %w", className, err)
			}

			params := parsed.Params
			sourceParams := slices.Clone(params)
			for i := range params {
				if len(params[i].Name) > 0 {
					params[i].Name = fixParamName(params[i].Name)
				}
			}

			baseScheme := types.TLBase{
				ID:        astClass.Vars["constructor"].Value,
				Layer:     layer,
				Params:    params,
				Namespace: astparser.FileNamespace(parent),
			}

			var hint string
			if parsed.IsMethod {
				hint = parent
			}
			mtProtoName, methLayer := astparser.FixTypeName(className, hint, false)
			if methLayer != 0 && (layer > methLayer || (layer == methLayer && allNames[layerSuffixRgx.ReplaceAllString(className, "")])) {
				continue
			}

			mtProtoName = lowerLeaf(mtProtoName)

			if parsed.IsMethod {
				if parsed.ReturnType == "" {
					continue
				}
				baseScheme.Type = parsed.ReturnType
				scheme.Methods = append(scheme.Methods, &types.TLMethod{
					TLBase: baseScheme,
					Method: mtProtoName,
				})
			} else {
				if bareType {
					baseScheme.Type, _ = astparser.FixTypeName(className, "", true)
				} else {
					baseScheme.Type, _ = astparser.FixTypeName(astClass.ExtendsName, astClass.ExtendsPackage, false)
				}
				if baseScheme.Type == "" {
					continue
				}
				addConcreteName(concreteNames, className, parent, mtProtoName)
				constructor := &types.TLConstructor{
					TLBase:    baseScheme,
					Predicate: mtProtoName,
				}
				sourceNames[constructor] = sourceParams
				scheme.Constructors = append(scheme.Constructors, constructor)
			}
		}
	}
	resolveTypes(&scheme, sourceNames, knownTypes)
	for _, method := range scheme.Methods {
		method.Type = resolveConcreteName(concreteNames, method.Type)
	}
	switch {
	case obfuscated:
		return &scheme, CoverageUsedObjects, nil
	case len(classes[consts.TlgenParent]) > 0:
		return &scheme, CoverageUsedMethods, nil
	}
	return &scheme, CoverageFull, nil
}
