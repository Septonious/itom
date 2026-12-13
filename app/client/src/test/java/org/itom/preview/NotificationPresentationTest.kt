package org.itom.preview
import org.junit.Assert.*
import org.junit.Test
class NotificationPresentationTest {
    @Test fun formatting() {
        assertEquals("124 Mbps ↓",notificationRate(124.0,"↓"))
        assertEquals("640 kbps ↑",notificationRate(.64,"↑"))
        assertEquals("— ↓",notificationRate(null,"↓"))
    }
    @Test fun optionalDns() {
        val c=ConnectionPresentation(downloadMbps=124.0,dnsUploadMbps=.64,dnsRttMs=42)
        assertEquals(1,notificationLines(c,false).size)
        assertEquals(2,notificationLines(c,true).size)
        assertEquals("640 kbps ↑",notificationLines(c,true)[1].up)
    }
}
