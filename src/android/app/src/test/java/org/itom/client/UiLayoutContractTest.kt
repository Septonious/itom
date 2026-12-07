package org.itom.client

import org.junit.Assert.*
import org.junit.Test

class UiLayoutContractTest {
    @Test fun regularControlsUseConsistentAccessibleMinimums() {
        assertEquals(16f, PageInset.value, 0f)
        assertEquals(14f, CardInset.value, 0f)
        assertEquals(12f, SectionGap.value, 0f)
        assertEquals(8f, ControlGap.value, 0f)
        assertEquals(56f, OptionMinHeight.value, 0f)
        assertTrue(OptionMinHeight.value >= 48f)
        assertTrue(SectionGap.value > ControlGap.value)
    }
}
