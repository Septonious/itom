package org.itom.preview

import androidx.compose.runtime.Composable

/** Optional diagnostic surface supplied by the IMAP field flavor only. */
internal interface FieldView {
    val title: String
    val subtitle: String
    @Composable fun Screen(foreground: Boolean)
}

internal data class VariantSession(
    val connection:ConnectionPresentation,
    val simulation:Boolean,
    val toggle:()->Boolean,
    val controls:@Composable ()->Unit,
    val field: FieldView? = null
)
