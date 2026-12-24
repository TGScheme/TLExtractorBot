package android

import (
	"fmt"
	"os"
	"path"
	"time"

	"github.com/Laky-64/gologging"
	"github.com/TGScheme/TLExtractorBot/internal/consts"

	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme"
	schemeTypes "github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
)

func ExtractScheme(workDir string, client *scheme.Client, branch string) (*schemeTypes.TLFullScheme, []string, bool, error) {
	start := time.Now()
	rawScheme, err := extractRawScheme(workDir)
	if err != nil {
		return nil, nil, false, err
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
	fullScheme, err := client.MergeSmartUpstream(rawScheme, schemeTypes.AndroidPatch, branch)
	if err != nil {
		return nil, nil, false, err
	}
	gologging.Info(fmt.Sprintf("android: merged the upstream in %s", time.Since(start).Round(time.Millisecond)))
	resolvePredicateResults(&fullScheme.MainApi)
	resolvePredicateResults(&fullScheme.E2EApi)
	_, err = os.Stat(path.Join(workDir, consts.TempTlgen))
	return fullScheme, extracted, err == nil, nil
}
