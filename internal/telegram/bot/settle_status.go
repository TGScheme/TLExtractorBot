package bot

func (ctx *Client) SettleStatus(html string) error {
	ctx.discardStatus()
	ctx.statusMutex.Lock()
	defer ctx.statusMutex.Unlock()
	if ctx.statusMessageID == 0 {
		return nil
	}
	return ctx.applyStatus(html, nil)
}
