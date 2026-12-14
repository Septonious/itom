package mobile

import "sync/atomic"

type trafficDiagnostics struct {
	udpVPN, udpDirect, udpFailures, udpRefused                                          atomic.Uint64
	openVPN, openDirect, openBlocked                                                    atomic.Uint64
	dnsWorkerRefusals, tcpWorkerRefusals                                                atomic.Uint64
	openAttempts, openEstablished, openFailures, openTimeouts                           atomic.Uint64
	workerRefusals, ipv6Blocked, udpBlocked, dnsFailures                                atomic.Uint64
	opening                                                                             atomic.Int64
	openPolicy, openCapacity, openClosed, openCanceled, openDNS, openRefused, openOther atomic.Uint64
}

type trafficSnapshot struct {
	DNSNoData, DNSAliasNoData, DNSNameErrors                                            uint64
	DNSBadEnvelope, DNSServFail, DNSRefused, DNSOtherError, DNSIncompleteAnswer         uint64
	DNSFailedA, DNSFailedAAAA, DNSFailedOther                                           uint64
	DNSPrimaryWins, DNSBackupWins, DNSInvalidReplies, DNSLookupFailures                 uint64
	DNSDirectTimeouts, DNSDirectErrors, DNSDirectRetries                                uint64
	DNSFallbackAttempts                                                                 uint64
	DNSFallbackAllowed                                                                  bool
	UDPVPN, UDPDirect, UDPFailures, UDPRefused                                          uint64
	UDPWorkers                                                                          int
	OpenVPN, OpenDirect, OpenBlocked                                                    uint64
	OpenPolicy, OpenCapacity, OpenClosed, OpenCanceled, OpenDNS, OpenRefused, OpenOther uint64
	DNSWorkerRefusals, TCPWorkerRefusals                                                uint64
	DNSWorkers, TCPWorkers                                                              int
	OpenAttempts, OpenEstablished, OpenFailures, OpenTimeouts                           uint64
	WorkerRefusals, IPv6Blocked, UDPBlocked, DNSFailures                                uint64
	Opening, ActiveTCP                                                                  int64
	Upload, Download                                                                    uint64
	DNSIMAPFallback                                                                     bool
	DNSCacheHits, DNSCacheMisses, DNSSharedQueries                                      uint64
	DNSAddressCacheEntries, DNSReplyCacheEntries                                        int
	TCPRetransmits, TCPTimeouts, TCPSendErrors, TUNDroppedPackets                       uint64
}

// Only cumulative counts and the session's resolver latch. No host names,
// resolver answers, socket addresses, query bytes or credential strings.
func (c *Client) trafficSnapshot() trafficSnapshot {
	d := &c.traffic
	s := trafficSnapshot{OpenPolicy: d.openPolicy.Load(), OpenCapacity: d.openCapacity.Load(), OpenClosed: d.openClosed.Load(), OpenCanceled: d.openCanceled.Load(), OpenDNS: d.openDNS.Load(), OpenRefused: d.openRefused.Load(), OpenOther: d.openOther.Load(), DNSWorkerRefusals: d.dnsWorkerRefusals.Load(), TCPWorkerRefusals: d.tcpWorkerRefusals.Load(), DNSWorkers: len(c.dnsSlots), TCPWorkers: len(c.slots), OpenAttempts: d.openAttempts.Load(), OpenEstablished: d.openEstablished.Load(), OpenFailures: d.openFailures.Load(), OpenTimeouts: d.openTimeouts.Load(), WorkerRefusals: d.workerRefusals.Load(), IPv6Blocked: d.ipv6Blocked.Load(), UDPBlocked: d.udpBlocked.Load(), DNSFailures: d.dnsFailures.Load(), Opening: d.opening.Load(), ActiveTCP: c.tcp.Load(), Upload: c.up.Load(), Download: c.down.Load()}
	s.UDPVPN, s.UDPDirect, s.UDPFailures, s.UDPRefused = d.udpVPN.Load(), d.udpDirect.Load(), d.udpFailures.Load(), d.udpRefused.Load()
	s.UDPWorkers = len(c.udpSlots)
	s.OpenVPN, s.OpenDirect, s.OpenBlocked = d.openVPN.Load(), d.openDirect.Load(), d.openBlocked.Load()
	// Read existing atomic TUN-stack counters only when a snapshot is requested.
	// No packet tracing, profiling worker or sampling timer runs on the phone.
	c.mu.Lock()
	nativeStack := c.stack
	c.mu.Unlock()
	if nativeStack != nil {
		stats := nativeStack.Stats()
		s.TCPRetransmits = stats.TCP.Retransmits.Value()
		s.TCPTimeouts = stats.TCP.Timeouts.Value()
		s.TCPSendErrors = stats.TCP.SegmentSendErrors.Value()
		s.TUNDroppedPackets = stats.DroppedPackets.Value()
	}
	if c.resolver != nil {
		s.DNSFallbackAllowed = c.resolver.settings.ITOMFallback
		s.DNSIMAPFallback = s.DNSFallbackAllowed && c.resolver.fallbackActive.Load() > 0
		s.DNSFallbackAttempts = c.resolver.fallbackAttempts.Load()
		s.DNSPrimaryWins, s.DNSBackupWins = c.resolver.primaryWins.Load(), c.resolver.backupWins.Load()
		s.DNSDirectTimeouts, s.DNSDirectErrors, s.DNSDirectRetries = c.resolver.directTimeouts.Load(), c.resolver.directErrors.Load(), c.resolver.directRetries.Load()
		r := c.resolver
		s.DNSNoData, s.DNSAliasNoData, s.DNSNameErrors = r.noData.Load(), r.aliasNoData.Load(), r.nameErrors.Load()
		s.DNSBadEnvelope = r.rejections[dnsBadEnvelope].Load()
		s.DNSServFail = r.rejections[dnsServFail].Load()
		s.DNSRefused = r.rejections[dnsRefused].Load()
		s.DNSOtherError = r.rejections[dnsOtherError].Load()
		s.DNSIncompleteAnswer = r.rejections[dnsIncompleteAnswer].Load()
		s.DNSInvalidReplies = s.DNSBadEnvelope + s.DNSServFail + s.DNSRefused + s.DNSOtherError + s.DNSIncompleteAnswer
		s.DNSFailedA, s.DNSFailedAAAA, s.DNSFailedOther = r.failedA.Load(), r.failedAAAA.Load(), r.failedOther.Load()
		s.DNSLookupFailures = s.DNSFailedA + s.DNSFailedAAAA + s.DNSFailedOther
		s.DNSCacheHits, s.DNSCacheMisses, s.DNSSharedQueries = c.resolver.cacheHits.Load(), c.resolver.cacheMisses.Load(), c.resolver.sharedQueries.Load()
		c.resolver.mu.Lock()
		s.DNSAddressCacheEntries, s.DNSReplyCacheEntries = len(c.resolver.cache), len(c.resolver.answers.entries)
		c.resolver.mu.Unlock()
	}
	return s
}
