package org.itom.client

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.lerp
import org.itom.domain.Phase
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ThemeContrastTest {
    private fun contrast(a: Color, b: Color): Float {
        val x = a.luminance(); val y = b.luminance()
        return (maxOf(x, y) + .05f) / (minOf(x, y) + .05f)
    }
    @Test fun textAndActionLabelsRemainReadableInDarkTheme() {
        assertTrue("Input boundaries need 3:1 contrast", contrast(Outline, Panel) >= 3f)
        listOf(Ink to Background, Ink to Panel, Muted to Panel, Muted to Background,
            OnAccent to Blue, OnAccent to Green, OnAccent to ActionBlue,
            Silver to Background, Green to Background, Red to Background,
            Blue to lerp(Color(0xFF1A2024), Blue, .27f), Green to lerp(Color(0xFF1A2024), Green, .27f)).forEach { (text, surface) ->
            assertTrue("Text contrast ${contrast(text, surface)} is below 4.5", contrast(text, surface) >= 4.5f)
        }
    }
    @Test fun connectionColorsAndAccentGate() {
        assertEquals(Silver, phaseColor(Phase.OFF))
        assertEquals(Silver, phaseColor(Phase.CONNECTING))
        assertEquals(Green, phaseColor(Phase.CONNECTED))
        assertEquals(Red, phaseColor(Phase.ERROR))
        assertFalse(homeAccentEnabled(Phase.OFF))
        assertFalse(homeAccentEnabled(Phase.CONNECTING))
        assertFalse(homeAccentEnabled(Phase.ERROR))
        assertTrue(homeAccentEnabled(Phase.CONNECTED))
    }
}
