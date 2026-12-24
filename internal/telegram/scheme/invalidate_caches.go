package scheme

import "time"

func (ctx *Client) InvalidateCaches() {
	ctx.syncDep.Lock()
	ctx.removedConstructors = make(map[string]bool)
	ctx.removedComputed = false
	ctx.upstream = nil
	ctx.syncDep.Unlock()

	ctx.releasedMutex.Lock()
	defer ctx.releasedMutex.Unlock()
	ctx.fingerprints = nil
	ctx.fallbackTry = make(map[int]time.Time)
}
