package scheme

import (
	"github.com/TGScheme/TLExtractorBot/internal/telegram/scheme/types"
)

func (ctx *Client) UpstreamTypes() map[string]bool {
	ctx.syncDep.Lock()
	defer ctx.syncDep.Unlock()
	names := make(map[string]bool)
	if ctx.upstream == nil {
		return names
	}
	for _, part := range []*types.TLScheme{&ctx.upstream.MainApi, &ctx.upstream.E2EApi} {
		for _, constructor := range part.Constructors {
			names[constructor.Type] = true
		}
	}
	return names
}
