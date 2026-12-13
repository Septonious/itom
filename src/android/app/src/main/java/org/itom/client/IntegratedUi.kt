package org.itom.client

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import org.itom.domain.*
import org.itom.preview.*
import org.itom.preview.Page as UiPage
import org.itom.preview.SocketCounts as UiSocketCounts
import org.itom.preview.Profile as DisplayProfile
import org.json.JSONObject
import java.util.Locale

@Composable
internal fun IntegratedTheme(motion: Boolean, content: @Composable BoxScope.() -> Unit) {
    CompositionLocalProvider(LocalRussian provides false, LocalUiMotion provides motion) {
        MaterialTheme(colorScheme = Dark) {
            Box(Modifier.fillMaxSize().background(Dark.background)) {
                SpaceBackdrop()
                content()
            }
        }
    }
}

private val destinations = mapOf(
    UiPage.Home to Page.HOME, UiPage.Profiles to Page.PROFILES,
    UiPage.Rules to Page.RULES, UiPage.Settings to Page.SETTINGS
)

@Composable
internal fun IntegratedNavigation(page: Page, motion: Boolean, navigate: (Page) -> Unit) {
    val selected = destinations.entries.firstOrNull { it.value.root == page.root }?.key ?: UiPage.Home
    GlassNavigation(destinations.keys.toList(), selected, motion) { navigate(destinations.getValue(it)) }
}

@Composable
internal fun IntegratedHome(config: PublicConfig, session: SessionSnapshot, motion: Boolean, toggle: () -> Unit) {
    val profile = config.selected?.let { DisplayProfile(it.profileId, "", it.serverId) }
    val data = LocalData(profiles = listOfNotNull(profile), selected = profile?.id.orEmpty())
    val connected = session.phase == Phase.CONNECTED
    val m = session.metrics
    val diagnostics = remember(session.transport) { TransportDiagnostics.parse(session.transport) }
    val configured = config.selected?.accounts?.count { it.enabled } ?: 0
    val sockets = diagnostics.socketCounts(session.phase, m.activeLines, configured)
    val connection = ConnectionPresentation(
        state = when (session.phase) {
            Phase.OFF -> LinkState.Idle
            Phase.CONNECTING -> LinkState.Starting
            Phase.CONNECTED -> LinkState.Connected
            Phase.ERROR -> LinkState.Failed
        },
        network = if (m.networkKind == NetworkKind.MOBILE) PreviewNetwork.Cellular else PreviewNetwork.Wifi,
        rttMs = m.rttMs.takeIf { connected },
        downloadMbps = if (connected) m.downBps / 1e6 else null,
        uploadMbps = if (connected) m.upBps / 1e6 else null,
        streams = m.tcp,
        sockets = UiSocketCounts(sockets.active, sockets.target, sockets.maximum)
    )
    val orbit = rememberSaveable { mutableFloatStateOf(0f) }
    val atmosphere = rememberSaveable { mutableFloatStateOf(0f) }
    val subtitle = when (session.phase) {
        Phase.ERROR -> session.error?.let { errorText(it) }
        Phase.CONNECTING -> "Tap to cancel"
        Phase.OFF -> profile?.let { "Tap to connect" }
        Phase.CONNECTED -> when (m.evidence) {
            NetworkEvidence.POSSIBLE_WHITELIST, NetworkEvidence.CAPTIVE -> m.evidence.label
            else -> ""
        }
    }
    val notice = remember(session.transport, connected) {
        if (connected) runCatching { JSONObject(session.transport).optString("ServerMessage") }.getOrNull() else null
    }
    Column(Modifier.fillMaxSize().padding(horizontal = 12.dp)) {
        if (!notice.isNullOrBlank()) {
            InfoCard(Modifier.fillMaxWidth().heightIn(max = 100.dp)) {
                Text(serverMessageText(notice), Modifier.verticalScroll(rememberScrollState()))
            }
        }
        Home(data, connection, orbit, atmosphere, motion, toggle, false, null, subtitle)
    }
}

@Composable
internal fun FieldMeasurements(session: SessionSnapshot) {
    val window = remember(session.transport) {
        runCatching { JSONObject(session.transport).optJSONObject("Echo30s") }.getOrNull()
    }
    InfoCard(Modifier.fillMaxWidth()) {
        if (session.phase == Phase.CONNECTED) {
            SmallNote(session.metrics.evidence.label)
            SmallNote(session.metrics.protectionLabel())
        }
        Text("IMAP echo · 30 seconds")
        if (session.phase == Phase.CONNECTED && window != null) {
            val count = window.optInt("Replies")
            SmallNote("$count replies · ${window.optInt("Timeouts")} timeouts · ${window.optInt("Uncertain")} uncertain")
            if (count > 0) {
                fun ms(key: String) = String.format(Locale.ROOT, "%.1f", window.optDouble(key))
                SmallNote("Min ${ms("MinMS")} · median ${ms("MedianMS")} ms")
                SmallNote("p95 ${ms("P95MS")} · p99 ${ms("P99MS")} · max ${ms("MaxMS")} ms")
            }
        } else SmallNote("Waiting for verified transport replies")
        val engine = remember { org.itom.nativecore.mobile.Mobile.version() }
        SmallNote("Engine $engine · ARM64")
    }
}

internal fun Metrics.protectionLabel() = when {
    lockdown -> "Block connections without VPN enabled"
    alwaysOn -> "Always-on VPN enabled · blocking off"
    else -> "Always-on VPN and blocking off"
}
