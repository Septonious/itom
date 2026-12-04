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
    val id = line.field("AccountID") ?: line.field("Account") ?: "—"
    val profile = config.profiles.find { it.profileId == session.profileId }
    val name = profile?.accounts?.find { it.id == id }?.name ?: line.field("Account") ?: id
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
    InfoCard(Modifier.fillMaxWidth(), accent = color, contentPadding = 14.dp) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text(name, Modifier.weight(1f), style = MaterialTheme.typography.titleMedium)
            GlowDot(color)
        }
        if (line.field("ControlBackpressure") == "true") {
            SmallNote("Mailbox cleanup is catching up; ordinary writes are paused.")
        }
        if (line.field("ReadinessReason") == "CARRIER_CLOSED" && session.phase != Phase.OFF) {
            SmallNote("One or more IMAP sockets are unavailable.")
        }
        Row(Modifier.fillMaxWidth()) {
            AccountMetric("Upload", rate("UpBps"), Green, Modifier.weight(1f))
            AccountMetric("Download", rate("DownBps"), Blue, Modifier.weight(1f))
        }
        Row(Modifier.fillMaxWidth()) {
            AccountMetric("Last RTT", latency("RTTMillis", "RTTFresh"), color, Modifier.weight(1f))
            AccountMetric("IMAP command RTT", latency("IMAPLatencyMillis", "IMAPLatencyFresh"), Ink, Modifier.weight(1f))
        }
        AccountMetric("IMAP sockets", "${activeSockets ?: "—"}/${assignedSockets ?: "—"}", color, Modifier.fillMaxWidth())
    }
}

@Composable private fun AccountMetric(label: String, value: String, color: Color, modifier: Modifier) {
    Column(modifier, verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Text(label, color = Muted, style = MaterialTheme.typography.labelSmall)
        Text(value, color = color, style = MaterialTheme.typography.bodyMedium)
    }
}
