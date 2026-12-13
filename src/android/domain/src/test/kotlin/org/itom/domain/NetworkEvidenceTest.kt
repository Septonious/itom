package org.itom.domain

import kotlin.test.assertEquals
import org.junit.Test

class NetworkEvidenceTest {
    private val monitor = WhitelistMonitor()
    private fun sample(t: Long, handle: Long? = 1L, validated: Boolean = false, captive: Boolean = false,
                       fresh: Boolean = true, enabled: Boolean = true, probe: Long = t) =
        monitor.observe(enabled, handle, validated, captive, true, t, probe, fresh)

    @Test fun onlyDistinctVerifiedRepliesOnOnePhysicalNetworkCount() {
        for (t in 1L..5000L step 500L) assertEquals(NetworkEvidence.UNKNOWN, sample(t, probe = 1L))
        assertEquals(NetworkEvidence.UNKNOWN, sample(5001))
        assertEquals(NetworkEvidence.UNKNOWN, sample(6001))
        assertEquals(NetworkEvidence.POSSIBLE_WHITELIST, sample(7001))
        assertEquals(NetworkEvidence.UNKNOWN, sample(8001, handle = 2))
        assertEquals(NetworkEvidence.UNKNOWN, sample(9001, handle = 2, fresh = false))
        assertEquals(NetworkEvidence.UNAVAILABLE, sample(10001, handle = null))
    }

    @Test fun captiveValidationAndDisableClearHistory() {
        for (t in 1000L..4000L step 1000L) sample(t)
        assertEquals(NetworkEvidence.CAPTIVE, sample(5000, validated = true, captive = true))
        assertEquals(NetworkEvidence.UNKNOWN, sample(6000))
        assertEquals(NetworkEvidence.VALIDATED, sample(7000, validated = true))
        assertEquals(NetworkEvidence.DISABLED, sample(8000, enabled = false))
        assertEquals(NetworkEvidence.UNKNOWN, sample(9000))
    }
}
