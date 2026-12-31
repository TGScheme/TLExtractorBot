package android

import (
	"fmt"
	"time"

	"github.com/Laky-64/gologging"

	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme"
	schemeTypes "github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
)

func ExtractScheme(workDir string, client *scheme.Client, branch string, known *schemeTypes.TLFullScheme) (*schemeTypes.TLFullScheme, []string, Coverage, error) {
	if err := client.RefreshUpstream(branch); err != nil {
		return nil, nil, CoverageFull, err
	}
	knownTypes := client.UpstreamTypes()
	if known != nil {
		for _, part := range []*schemeTypes.TLScheme{&known.MainApi, &known.E2EApi} {
			for _, constructor := range part.Constructors {
				knownTypes[constructor.Type] = true
			}
		}
	}
	start := time.Now()
	rawScheme, coverage, err := extractRawScheme(workDir, knownTypes)
	if err != nil {
		return nil, nil, CoverageFull, err
	}
	gologging.Info(fmt.Sprintf("android: parsed the sources in %s", time.Since(start).Round(time.Millisecond)))
	extracted := make([]string, 0, len(rawScheme.Constructors)+len(rawScheme.Methods))
	for _, constructor := range rawScheme.Constructors {
		extracted = append(extracted, scheme.ParseConstructor(constructor.Constructor()))
	}
	for _, method := range rawScheme.Methods {
		extracted = append(extracted, scheme.ParseConstructor(method.Constructor()))
	}
	start = time.Now()
	fullScheme, err := client.MergeSmartUpstream(rawScheme, schemeTypes.AndroidPatch)
	if err != nil {
		return nil, nil, CoverageFull, err
	}
	gologging.Info(fmt.Sprintf("android: merged the upstream in %s", time.Since(start).Round(time.Millisecond)))
	resolvePredicateResults(&fullScheme.MainApi)
	resolvePredicateResults(&fullScheme.E2EApi)
	return fullScheme, extracted, coverage, nil
}
