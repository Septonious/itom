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

    @Test fun atmosphereIsPeriodicAtItsOwnWrap() {
        val turn=2f*kotlin.math.PI.toFloat()
        for(band in 0..16) for(j in -12..12) for(small in listOf(false,true)) {
            val u=j/10f
            assertEquals(atmosphereBandWave(u,band,0f,small),atmosphereBandWave(u,band,turn,small),0.00001f)
            assertEquals(atmosphereBandWave(u,band,turn-.0001f,small),atmosphereBandWave(u,band,.0001f,small),0.0003f)
        }
    }
    @Test fun atmosphereDoesNotResetWhenMoonWraps() {
        val turn=2f*kotlin.math.PI.toFloat()
        val orbit=advanceOrbit(turn-.001f,20_000_000L,true)
        val clouds=advanceAtmosphere(1.7f,20_000_000L,true)
        assertTrue(orbit<.01f)
        assertEquals(1.7012f,clouds,.00001f)
        assertEquals(clouds,advanceAtmosphere(clouds,1_000_000_000L,false),0f)
    }

    @Test fun cachedBandCoefficientsMatchOriginal() {
        for(i in 0..16) for(j in -12..12) for(k in 0..8) {
            val u=j/10f
            val phase=k*.7f
            val coeff=atmosphereBandCoefficients(u,i)
            assertEquals(atmosphereBandWave(u,i,phase),coeff.sample(kotlin.math.sin(phase),kotlin.math.cos(phase)),.00001f)
        }
    }
    @Test fun networkProtectionPreferencesAreOptIn() {
        assertFalse(Preferences().hotspotThroughVpn)
        assertFalse(Preferences().killSwitch)
        assertTrue(Preferences().copy(hotspotThroughVpn=true).hotspotThroughVpn)
        assertTrue(Preferences().copy(killSwitch=true).killSwitch)
    }
}
