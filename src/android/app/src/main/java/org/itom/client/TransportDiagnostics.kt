package org.itom.client

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import kotlinx.serialization.json.JsonObject
import org.itom.domain.*

@Composable fun TransportLine(config: PublicConfig, session: SessionSnapshot, line: JsonObject) {
    val id = line.field("AccountID") ?: "—"
    val name = "Account $id"
    val activeSockets = line.field("ActiveLines")?.toIntOrNull()
    val assignedSockets = line.field("TotalLines")?.toIntOrNull()
    val color = when {
        session.phase == Phase.OFF || assignedSockets == 0 -> Muted
        line.field("Ready") == "true" -> Green
        line.field("ReadinessReason") == "CARRIER_CLOSED" -> Yellow
        diagnosticLevel(line.field("ReadinessReason").orEmpty()) == DiagnosticLevel.ERROR -> Red
        else -> Yellow
    }
    fun rate(key: String): String = if (line.field("RateReady") == "false") "Measuring…" else line.field(key)?.toLongOrNull()?.let(Presentation::rate) ?: "—"
    fun latency(key: String, freshKey: String): String {
        val ms = line.field(key)?.toLongOrNull()?.takeIf { it > 0 } ?: return "—"
        val stale = session.phase == Phase.OFF || line.field(freshKey) == "false"
        return if (stale) "$ms ms (stale)" else "$ms ms"
    }
    InfoCard(Modifier.fillMaxWidth(), accent = color, contentPadding = 8.dp) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            UiLabel(name, Modifier.weight(1f), style = MaterialTheme.typography.labelMedium)
            UiLabel("${activeSockets ?: "—"}/${assignedSockets ?: "—"} sockets", color = color, style = MaterialTheme.typography.labelSmall)
        }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            AccountMetric("↑ / ↓", "${rate("UpBps")} / ${rate("DownBps")}", Ink, Modifier.weight(1.4f))
            AccountMetric("Delivery", latency("RTTMillis", "RTTFresh"), color, Modifier.weight(1f))
            AccountMetric("IMAP cmd", latency("IMAPLatencyMillis", "IMAPLatencyFresh"), Ink, Modifier.weight(1f))
        }
        if (line.field("ControlBackpressure") == "true") SmallNote("Mailbox cleanup is catching up.")
        if (line.field("ReadinessReason") == "CARRIER_CLOSED" && session.phase != Phase.OFF) SmallNote("IMAP socket unavailable.")
    }
}

@Composable private fun AccountMetric(label: String, value: String, color: Color, modifier: Modifier) {
    Column(modifier, verticalArrangement = Arrangement.spacedBy(2.dp)) {
        UiLabel(label, color = Muted, style = MaterialTheme.typography.labelSmall)
        UiLabel(value, color = color, style = MaterialTheme.typography.bodyMedium)
    }
}


@Composable fun LiveLatencyPanel(session: SessionSnapshot) {
    val dns = androidx.compose.runtime.remember(session.transport) {
        runCatching { org.json.JSONObject(session.transport).optJSONObject("DNS") }.getOrNull()
    }
    val connected = session.phase == Phase.CONNECTED
    val admissible = connected && dns?.optBoolean("feedback_admissible") == true
    val dnsFresh = connected && dns?.optString("state") in setOf("ready", "degraded") &&
        (dns?.optLong("authenticated_age_ms", Long.MAX_VALUE) ?: Long.MAX_VALUE) <= 750
    val dnsMs = dns?.optLong("probe_rtt_ms", 0L)?.takeIf { it > 0 && dnsFresh }
    InfoCard(Modifier.fillMaxWidth(), contentPadding = 10.dp) {
        UiLabel("Live latency", style = MaterialTheme.typography.titleMedium)
        Row(Modifier.fillMaxWidth()) {
            AccountMetric("Ingress RTT", Presentation.rtt(session.metrics.rttMs.takeIf { connected }), Ink, Modifier.weight(1f))
            AccountMetric("DNS exchange RTT", dnsMs?.let { "$it ms" } ?: "—", if (admissible) Green else Muted, Modifier.weight(1f))
        }
        SmallNote("Ingress RTT measures the same ITOM server echo as Home and the notification. DNS RTT measures a single authenticated exchange. Neither includes an external speedtest destination.")
        if (dns != null && connected) {
            UiLabel("DNS: ${dns.optString("state")} · feedback ${if(admissible) "active" else "standby"} · ${dns.optInt("healthy")}/${dns.optInt("total")} resolvers")
            val copies = dns.optJSONObject("feedback_copies")
            if (copies != null) SmallNote("Avoided mail: ${copies.optLong("mail_avoided")} · fallback: ${copies.optLong("mail_fallback")} · bypass: ${copies.optLong("bypassed")}")
        }
        SmallNote("Account delivery RTT and IMAP command RTT describe different mailbox operations, not the ingress echo.")
    }
}
