package core

// EmbeddedCapacityLimits exposes the existing controller's payload and credit
// bounds to its owning application. It neither probes nor changes admission.
func (c *Client) EmbeddedCapacityLimits() (data, reads, uploadBytes, downloadBytes int) {
	c.adaptiveMu.Lock()
	defer c.adaptiveMu.Unlock()
	return cap(c.dataSlots), c.receiveLimitLocked(), c.uploadSize, downloadCapacity(c.Profile)
}
