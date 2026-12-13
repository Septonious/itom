package org.itom.domain

import kotlin.test.*

class BearerTransitionTest {
    @Test fun changingLinksIgnoreSuspensionAndCallbackOrder() {
        val wifi = NetworkCandidate(1, NetworkKind.WIFI, true)
        val mobile = NetworkCandidate(2, NetworkKind.MOBILE, true)
        val suspended = wifi.copy(suspended = true)
        repeat(100) {
            val candidates = listOf(suspended, mobile)
            assertEquals(mobile, selectUnderlyingNetwork(if (it % 2 == 0) candidates else candidates.reversed(), 1, 1))
            assertNull(selectUnderlyingNetwork(listOf(suspended), 1, 1))
            assertEquals(wifi, selectUnderlyingNetwork(listOf(wifi, mobile), 1, 2))
        }
        val captive = wifi.copy(captive = true, validated = false)
        val restricted = mobile.copy(validated = false)
        assertEquals(restricted, selectUnderlyingNetwork(listOf(captive, restricted), 1, 1))
        assertEquals(restricted, selectUnderlyingNetwork(listOf(restricted), null, 2))
    }

    @Test fun connectivityRequiresTheCurrentAuthenticatedGrant() {
        assertTrue(transportReady(true, false, true, 2, 8, false))
        assertFalse(transportReady(true, true, true, 8, 32, false))
        assertFalse(transportReady(false, false, true, 8, 32, false))
        assertFalse(transportReady(true, false, false, 8, 32, false))
        assertFalse(transportReady(true, false, true, 1, 8, false))
        assertFalse(transportReady(true, false, true, 2, 8, true))
    }

    @Test fun freshDemandAfterIdleDoesNotInheritAnOldStall() {
        val p = TransportProgress(true, 3, false, 250_000, 250_000, 100, 1, 255, 7)
        fun decide(sample: TransportProgress) = transportRecoveryStep(sample.withPendingDemand())
        assertEquals(RecoveryStep.NONE, decide(p))
        assertEquals(RecoveryStep.NONE, decide(p.copy(pendingPackets = 0)))
        val stalled = p.copy(oldestPendingAgeMs = 15_000)
        assertEquals(RecoveryStep.ACCOUNT, decide(stalled))
        assertEquals(RecoveryStep.NONE, decide(stalled.copy(appPayloadAgeMs = 100)))
        assertEquals(RecoveryStep.NONE, decide(stalled.copy(underlyingAvailable = false)))
        assertEquals(RecoveryStep.RESTART, decide(stalled.copy(oldestPendingAgeMs = 180_000)))
    }
}
