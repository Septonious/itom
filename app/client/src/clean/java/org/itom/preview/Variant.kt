package org.itom.preview

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember

internal fun variantInitialData(data:LocalData):LocalData=data

@Composable internal fun rememberVariantSession(data:LocalData,foreground:Boolean):VariantSession {
    return remember { VariantSession(ConnectionPresentation(),false,{false},{}) }
}
@Composable internal fun VariantNotification(data:LocalData,connection:ConnectionPresentation,foreground:Boolean) = Unit
@Composable internal fun VariantNotificationControls() = Unit
