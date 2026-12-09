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
        val path = line["PathRTT"] as? JsonObject
        fun ms(key: String) = path?.field(key)?.toLongOrNull()?.takeIf { it > 0 }?.toString() ?: "—"
        UiLabel("Exit RTT (3s): ${ms("MinMS")} / ${ms("LatestMS")} / ${ms("MaxMS")} ms", style = MaterialTheme.typography.labelSmall)
        if ((path?.field("Failures")?.toLongOrNull() ?: 0L) > 0L) SmallNote("Probe timeouts: ${path?.field("Failures")}")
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
    val root = androidx.compose.runtime.remember(session.transport) {
        runCatching { org.json.JSONObject(session.transport) }.getOrNull()
    }
    val dns = root?.optJSONObject("DNS")
    val exit = root?.optJSONObject("ExitProbe")
    val ingress = root?.optJSONObject("IngressProbe")
    val now = root?.optLong("SampledAtMS", 0L) ?: 0L
    val ingressAge = now - (ingress?.optLong("SampledAtMS", 0L) ?: 0L)
    val ingressMs = ingress?.optInt("RTTMillis", 0)?.takeIf {
        it > 0 && ingressAge in 0L..8000L && ingress?.optString("Failure").isNullOrEmpty()
    }
    val connected = session.phase == Phase.CONNECTED
    val admissible = connected && dns?.optBoolean("feedback_admissible") == true
    val dnsFresh = connected && dns?.optString("state") in setOf("ready", "degraded") &&
        (dns?.optLong("authenticated_age_ms", Long.MAX_VALUE) ?: Long.MAX_VALUE) <= 750
    val dnsMs = dns?.optLong("probe_rtt_ms", 0L)?.takeIf { it > 0 && dnsFresh }
    InfoCard(Modifier.fillMaxWidth(), contentPadding = 10.dp) {
        UiLabel("Live latency", style = MaterialTheme.typography.titleMedium)
        Row(Modifier.fillMaxWidth()) {
            AccountMetric(if (exit?.optString("Route") == "direct") "Direct RU RTT" else "Exit RTT", Presentation.rtt(session.metrics.rttMs.takeIf { connected }), Ink, Modifier.weight(1f))
            AccountMetric("DNS exchange RTT", dnsMs?.let { "$it ms" } ?: "—", if (admissible) Green else Muted, Modifier.weight(1f))
        }
        Row(Modifier.fillMaxWidth()) {
            AccountMetric("Ingress RTT", Presentation.rtt(ingressMs.takeIf { connected }), Ink, Modifier.weight(1f))
            AccountMetric("Exit stream setup", exit?.optLong("SetupMillis", 0L)?.takeIf { it > 0 && connected }?.let { "$it ms" } ?: "—", Muted, Modifier.weight(1f))
        }
        if (connected && !exit?.optString("Failure").isNullOrEmpty()) SmallNote("Exit probe failed; no ingress substitution.")
        SmallNote("Home and notification show ordinary DATA RTT to the exit (RU in direct mode). Ingress and DNS are control-path timings. Stream setup is separate.")
        if (dns != null && connected) {
            UiLabel("DNS: ${dns.optString("state")} · feedback ${if(admissible) "active" else "standby"} · ${dns.optInt("healthy")}/${dns.optInt("total")} resolvers")
            SmallNote("Engine generation ${dns.optInt("engine_generation")} · timeouts ${dns.optLong("timeouts")} · QPS ceiling ${dns.optInt("wire_qps_limit")}")
            val copies = dns.optJSONObject("feedback_copies")
            if (copies != null) SmallNote("Avoided mail: ${copies.optLong("mail_avoided")} · fallback: ${copies.optLong("mail_fallback")} · bypass: ${copies.optLong("bypassed")}")
        }
        SmallNote("Account delivery RTT and IMAP command RTT describe different mailbox operations, not the ingress echo.")
    }
}


@Composable fun ResolverDiagnostics(session: SessionSnapshot) {
    val dns = androidx.compose.runtime.remember(session.transport) {
        runCatching { org.json.JSONObject(session.transport).optJSONObject("DNS") }.getOrNull()
    }
    if (dns == null || !dns.optBoolean("configured")) {
        SmallNote("DNS resolver metrics appear when the configured DNS transport starts.")
        return
    }
    InfoCard(Modifier.fillMaxWidth(), contentPadding = 8.dp) {
        UiLabel("${dns.optInt("healthy")}/${dns.optInt("total")} resolvers · ${dns.optString("state")}")
        SmallNote("↑ ${Presentation.byteRate(dns.optLong("wire_upload_bps"))}  ↓ ${Presentation.byteRate(dns.optLong("wire_download_bps"))} · ${dns.optDouble("actual_wire_qps", 0.0).toInt()} QPS")
        SmallNote("Wire traffic includes protocol feedback; future fast DATA uses the same counters.")
    }
    val rows = dns.optJSONArray("resolvers")
    if (rows == null || rows.length() == 0) SmallNote("Discovering resolvers…")
    if (rows != null) for (i in 0 until rows.length()) {
        val h = rows.optJSONObject(i) ?: continue
        val healthy = h.optBoolean("healthy") && session.phase == Phase.CONNECTED
        val color = if (healthy) Green else Muted
        fun latency(key: String) = h.optDouble(key, 0.0).takeIf { it > 0 }?.toInt()?.let { "$it ms" } ?: "—"
        InfoCard(Modifier.fillMaxWidth(), accent = color, contentPadding = 8.dp) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                UiLabel(h.optString("endpoint"), Modifier.weight(1f), style = MaterialTheme.typography.labelMedium)
                UiLabel(if (healthy) h.optString("transport").uppercase() else "Unavailable", color = color, style = MaterialTheme.typography.labelSmall)
            }
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                AccountMetric("RTT / min", "${latency("rtt_ms")} / ${latency("min_rtt_ms")}", color, Modifier.weight(1.3f))
                AccountMetric("QPS / replies", "${h.optDouble("query_rate",0.0).toInt()} / ${h.optDouble("reply_rate",0.0).toInt()}", Ink, Modifier.weight(1f))
                AccountMetric("Loss", String.format(java.util.Locale.ROOT, "%.1f%%", h.optDouble("loss_percent",0.0)), color, Modifier.weight(.7f))
            }
            SmallNote("Timeouts ${h.optLong("timeouts")} · errors ${h.optLong("errors")} · in flight ${h.optInt("in_flight")}/${h.optInt("capacity")} · queued ${h.optInt("queued")}")
        }
    }
}
