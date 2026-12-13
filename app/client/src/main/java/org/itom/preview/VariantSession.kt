package org.itom.preview

import androidx.compose.runtime.Composable

/** UI-only integration seam. The clean and simulation implementations are separate source sets. */
internal data class VariantSession(
    val connection:ConnectionPresentation,
    val simulation:Boolean,
    val toggle:()->Boolean,
    val controls:@Composable ()->Unit
)
