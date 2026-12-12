package org.itom.preview

import org.junit.Assert.*
import org.junit.Test

class AppPolicyPreviewTest {
    @Test fun predictedAutomaticPolicy() {
        assertEquals(Policy.Direct, previewAppPolicy("ru.example.app", "Example", true, null))
        assertEquals(Policy.Direct, previewAppPolicy("com.ozon.app.android", "Ozon", true, null))
        assertEquals(Policy.VPN, previewAppPolicy("org.example.app", "Example", true, null))
        assertEquals(Policy.VPN, previewAppPolicy("ru.example.app", "Example", false, null))
        assertEquals(Policy.VPN, previewAppPolicy("ru.example.app", "Example", true, Policy.VPN))
        assertEquals(Policy.Block, previewAppPolicy("ru.example.app", "Example", true, Policy.Block))
        assertEquals(Policy.Direct, previewAppPolicy("org.example.app", "Example", true, Policy.Direct))
    }
}
