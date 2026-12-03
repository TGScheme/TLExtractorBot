package scheme

func (ctx *Client) UpstreamLayer() int {
	ctx.syncDep.Lock()
	defer ctx.syncDep.Unlock()
	if ctx.upstream == nil {
		return 0
	}
	return ctx.upstream.Layer
}
