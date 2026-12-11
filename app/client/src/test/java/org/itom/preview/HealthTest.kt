package org.itom.preview

import org.junit.Assert.*
import org.junit.Test

class HealthTest {
    @Test fun wifiBoundaries() {
        assertEquals(HealthLevel.Unknown,rttHealth(null,PreviewNetwork.Wifi))
        assertEquals(HealthLevel.Good,rttHealth(199,PreviewNetwork.Wifi))
        assertEquals(HealthLevel.Warning,rttHealth(200,PreviewNetwork.Wifi))
        assertEquals(HealthLevel.Warning,rttHealth(400,PreviewNetwork.Wifi))
        assertEquals(HealthLevel.Critical,rttHealth(401,PreviewNetwork.Wifi))
    }
    @Test fun cellularBoundaries() {
        assertEquals(HealthLevel.Good,rttHealth(299,PreviewNetwork.Cellular))
        assertEquals(HealthLevel.Warning,rttHealth(300,PreviewNetwork.Cellular))
        assertEquals(HealthLevel.Warning,rttHealth(500,PreviewNetwork.Cellular))
        assertEquals(HealthLevel.Critical,rttHealth(501,PreviewNetwork.Cellular))
    }
    @Test fun allocatedSocketHealth() {
        assertEquals(HealthLevel.Unknown,SocketCounts(0,null,null).health)
        assertEquals(HealthLevel.Unknown,SocketCounts(0,0,24).health)
        assertEquals(HealthLevel.Good,SocketCounts(8,8,24).health)
        assertEquals(HealthLevel.Warning,SocketCounts(7,8,24).health)
        assertEquals(HealthLevel.Warning,SocketCounts(4,8,24).health)
        assertEquals(HealthLevel.Critical,SocketCounts(3,8,24).health)
        assertEquals(HealthLevel.Critical,SocketCounts(0,8,24).health)
        assertEquals("8 / 8 / 24",SocketCounts(8,8,24).label)
        assertEquals("0 / — / —",SocketCounts(0,null,null).label)
    }
}