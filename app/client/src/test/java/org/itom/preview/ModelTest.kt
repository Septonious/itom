package org.itom.preview
import org.junit.Assert.*
import org.junit.Test
class ModelTest {
    @Test fun deletingSelectedProfileSelectsNext() {
        val d=LocalData(profiles=listOf(Profile("a","A","demo"),Profile("b","B","demo")),selected="a")
        assertEquals("b",d.remove("a").selected)
        assertEquals("",d.remove("a").remove("b").selected)
        assertEquals(d,d.select("missing"))
    }
    @Test fun reorderIsBoundedAndStable() {
        val a=Rule("a","Port","443",Policy.VPN)
        val b=Rule("b","Domain","example.org",Policy.Direct)
        val d=LocalData(rules=listOf(a,b))
        assertEquals(d,d.moveRule(0,-1))
        assertEquals(listOf(b,a),d.moveRule(0,1).rules)
        assertEquals(d,d.moveRule(1,1))
    }
    @Test fun validation() {
        assertTrue(validName("Demo")); assertFalse(validName(" "))
        assertTrue(validRule("Domain","example.org")); assertFalse(validRule("Domain","-a.example"))
        assertTrue(validRule("Port","65535")); assertFalse(validRule("Port","65536"))
        assertFalse(validRule("Port","foo"))
        assertTrue(validRule("CIDR","192.0.2.0/24"))
        assertFalse(validRule("CIDR","bad/999"))
    }
}
