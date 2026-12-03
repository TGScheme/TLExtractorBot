package scheme

import (
	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
)

func (ctx *Client) UpstreamObjects(layer int) map[string]bool {
	ctx.syncDep.Lock()
	defer ctx.syncDep.Unlock()
	if ctx.upstream == nil || ctx.upstream.Layer < layer {
		return nil
	}
	ids := make(map[string]bool)
	for _, part := range []*types.TLScheme{&ctx.upstream.MainApi, &ctx.upstream.E2EApi} {
		for _, constructor := range part.Constructors {
			ids[ParseConstructor(constructor.Constructor())] = true
		}
		for _, method := range part.Methods {
			ids[ParseConstructor(method.Constructor())] = true
		}
	}
	return ids
}
