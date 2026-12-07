package org.itom.domain
import org.junit.Test
import kotlin.test.assertEquals
class NetworkRttTest {
 @Test fun thresholdsAndHandover() {
  for ((kind, limits) in listOf(NetworkKind.WIFI to (200 to 400), NetworkKind.MOBILE to (300 to 500), NetworkKind.OTHER to (200 to 400))) {
   val (green, yellow) = limits
   assertEquals(0, Presentation.networkRttBand(null, kind))
   assertEquals(1, Presentation.networkRttBand(green-1, kind))
   assertEquals(2, Presentation.networkRttBand(green, kind))
   assertEquals(2, Presentation.networkRttBand(yellow, kind))
   assertEquals(3, Presentation.networkRttBand(yellow+1, kind))
  }
  assertEquals(2, Presentation.networkRttBand(250, NetworkKind.WIFI))
  assertEquals(1, Presentation.networkRttBand(250, NetworkKind.MOBILE))
 }
}
