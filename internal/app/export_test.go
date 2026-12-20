package app

func (c *SearchCooldown) EntryCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.until)
}
