package org.itom.preview

import org.junit.Assert.*
import org.junit.Test

class PresentationTest {
    @Test fun noSyntheticProfileOrMeasurement() {
        assertTrue(LocalData().profiles.isEmpty())
        assertEquals("",LocalData().selected)
        val c=ConnectionPresentation()
        assertEquals(LinkState.Idle,c.state)
        assertNull(c.rttMs); assertNull(c.ingressRttMs); assertNull(c.dnsRttMs)
        assertNull(c.downloadMbps); assertNull(c.uploadMbps)
        assertEquals(0,c.streams)
        assertEquals(HealthLevel.Unknown,c.sockets.health)
    }
    @Test fun orbitalMotionUsesVisibleConnectionState() {
        assertTrue(orbitSpinning(LinkState.Connected,LinkState.Connected,true,true))
        assertTrue(orbitSpinning(LinkState.Starting,LinkState.Idle,false,true))
        assertFalse(orbitSpinning(LinkState.Connected,LinkState.Connected,true,false))
        assertFalse(orbitSpinning(LinkState.Stopping,LinkState.Connected,true,true))
        assertFalse(orbitSpinning(LinkState.Failed,LinkState.Connected,true,true))
        assertFalse(orbitSpinning(LinkState.Idle,LinkState.Connected,false,true))
    }
    @Test fun orbitPreservesPhaseWhenStoppedAndResumes() {
        val start=advanceOrbit(1.2f,20_000_000L,true)
        assertEquals(start,advanceOrbit(start,1_000_000_000L,false),0f)
        assertEquals(start,advanceOrbit(start,20_000_000L,false),0f)
        assertTrue(advanceOrbit(start,20_000_000L,true)>start)
        assertEquals(start,advanceOrbit(start,-1L,true),0f)
        assertEquals(advanceOrbit(start,50_000_000L,true),advanceOrbit(start,2_000_000_000L,true),0f)
    }
}
