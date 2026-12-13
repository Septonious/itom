package org.itom.client

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import kotlinx.serialization.json.JsonObject
import org.itom.domain.*
import org.json.JSONObject
import java.util.Locale

// Use the same column boundaries for live measurements and account details.
// Keep labels attached to their values when font scaling leaves too little room.
internal data class Reading(val name: String, val value: String, val tint: Color = Ink)

@Composable
internal fun Readings(vararg values: Reading) {
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        val width = maxWidth.value / LocalDensity.current.fontScale
        val columns = when {
            width < 188 -> 1
            values.size == 4 && width >= 296 -> 4
            else -> 2
        }
        Column(verticalArrangement = Arrangement.spacedBy(SectionGap)) {
            values.asList().chunked(columns).forEach { group ->
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(ControlGap)) {
                    group.forEach { v ->
                        Column(Modifier.weight(1f)) {
                            Text(v.name, style = MaterialTheme.typography.labelSmall, color = Muted)
                            Text(v.value, style = MaterialTheme.typography.bodyMedium, color = v.tint)
                        }
                    }
                    repeat(columns - group.size) { Spacer(Modifier.weight(1f)) }
                }
            }
        }
    }
}

@Composable
internal fun ConnectionReadout(session: SessionSnapshot, view: TransportDiagnostics) {
    val live = session.phase == Phase.CONNECTED
    val root = remember(session.transport) {
        runCatching { JSONObject(session.transport) }.getOrNull()
    }
    val route = root?.optJSONObject("ExitProbe")
    val ingress = root?.optJSONObject("IngressProbe")
    val age = (root?.optLong("SampledAtMS") ?: 0L) - (ingress?.optLong("SampledAtMS") ?: 0L)
    val ingressMs = ingress?.optInt("RTTMillis")?.takeIf {
        it > 0 && age in 0L..8000L && ingress.optString("Failure").isEmpty()
    }
    val routeLabel = when (route?.optString("Route")) {
        "direct" -> "Direct RTT"
        "exit" -> "Exit RTT"
        else -> "Route RTT"
    }
    val failed = !route?.optString("Failure").isNullOrEmpty()
    InfoCard(Modifier.fillMaxWidth()) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text("Connection", Modifier.weight(1f), style = MaterialTheme.typography.titleMedium)
            StatusLabel(if (session.phase == Phase.ERROR) "Failed" else phaseName(session.phase), phaseColor(session.phase))
        }
        if (!live) return@InfoCard
        Readings(
            Reading(routeLabel, if (failed) "Failed" else Presentation.rtt(session.metrics.rttMs), if (failed) Red else Ink),
            Reading("Ingress RTT", Presentation.rtt(ingressMs))
        )
        Readings(Reading("TCP connections", view.root.field("TCP") ?: "—"),
            Reading("Tunnel streams", view.root.field("TransportStreams") ?: "—"))
        val window = root?.optJSONObject("Echo30s")
        if (window != null) {
            HorizontalDivider(color = Outline)
            val replies = window.optInt("Replies")
            val lost = window.optInt("Timeouts")
            val uncertain = window.optInt("Uncertain")
            Text("IMAP echo · 30 s · $replies replies", style = MaterialTheme.typography.labelMedium)
            if (replies > 0) {
                fun ms(key: String) = window.optDouble(key).takeIf { it.isFinite() }?.let {
                    String.format(Locale.ROOT, "%.1f", it)
                } ?: "—"
                Readings(Reading("Min · ms", ms("MinMS")), Reading("Median", ms("MedianMS")),
                    Reading("P95", ms("P95MS")), Reading("Max", ms("MaxMS")))
            }
            if (lost > 0 || uncertain > 0) SmallNote("$lost timeouts · $uncertain uncertain", color = Yellow)
        }
    }
}

@Composable
internal fun TransportLine(line: JsonObject) {
    var expanded by remember { mutableStateOf(false) }
    val path = line["PathRTT"] as? JsonObject
    val tint = when {
        line.field("Ready") == "true" -> Green
        line.field("ReadinessReason") == "CARRIER_CLOSED" -> Yellow
        diagnosticLevel(line.field("ReadinessReason").orEmpty()) == DiagnosticLevel.ERROR -> Red
        else -> Yellow
    }
    fun rate(key: String) = if (line.field("RateReady") == "false") "—"
        else line.field(key)?.toLongOrNull()?.let(Presentation::rate) ?: "—"
    fun latency(key: String, fresh: String): String {
        if (line.field(fresh) == "false") return "Stale"
        return line.field(key)?.toLongOrNull()?.takeIf { it > 0 }?.let { "$it ms" } ?: "—"
    }
    val active = line.field("ActiveLines") ?: "—"
    val assigned = line.field("TotalLines") ?: "—"
    InfoCard(Modifier.fillMaxWidth(), onClick = { expanded = !expanded }) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(ControlGap)) {
            Text("Account ${line.field("AccountID") ?: "—"}", Modifier.weight(1f), style = MaterialTheme.typography.titleSmall)
            StatusLabel("$active/$assigned sockets", tint)
            Text(if (expanded) "−" else "+", color = Muted)
        }
        Readings(Reading("Delivery", latency("RTTMillis", "RTTFresh")),
            Reading("IMAP command", latency("IMAPLatencyMillis", "IMAPLatencyFresh")))
        if (line.field("ControlBackpressure") == "true") SmallNote("Mailbox cleanup pending", color = Yellow)
        if (line.field("ReadinessReason") == "CARRIER_CLOSED") SmallNote("IMAP socket unavailable", color = Yellow)
        if (expanded) {
            HorizontalDivider(color = Outline)
            Readings(Reading("Download", rate("DownBps")), Reading("Upload", rate("UpBps")))
            val count = path?.field("Samples") ?: "0"
            Text("Mail RTT · 3 s · $count replies", style = MaterialTheme.typography.labelMedium)
            fun ms(key: String) = path?.field(key)?.toLongOrNull()?.takeIf { it > 0 }?.toString() ?: "—"
            Readings(Reading("Min · ms", ms("MinMS")), Reading("Median", ms("MedianMS")),
                Reading("P95", ms("P95MS")), Reading("Max", ms("MaxMS")))
            val failures = path?.field("Failures")?.toLongOrNull() ?: 0L
            if (failures > 0L) SmallNote("$failures session probe failures", color = Yellow)
        }
    }
}
