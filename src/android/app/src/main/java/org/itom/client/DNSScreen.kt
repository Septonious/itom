package org.itom.client

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import org.json.JSONObject
import androidx.compose.ui.Modifier
import org.itom.domain.*

@Composable fun DNSScreen(config: PublicConfig, session: SessionSnapshot, busy: Boolean, onSave: (DNSSettings) -> Unit) {
    var value by remember(config.revision) { mutableStateOf(config.settings.dnsResolver) }
    var error by remember { mutableStateOf<String?>(null) }
    val editable = !busy && !config.loading
    PageColumn {
        InfoCard(Modifier.fillMaxWidth()) {
            UiLabel("Direct DNS", style = MaterialTheme.typography.titleMedium)
            DNSNote(if (value.backup.isBlank()) "Only the primary resolver is used."
                else "Both resolvers race. Positive answers are cached for 1,000 seconds.")
            OutlinedTextField(value.primary, { value = value.copy(primary = it.trim()); error = null },
                label = { UiLabel("Primary resolver") }, singleLine = true, enabled = editable, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(value.backup, { value = value.copy(backup = it.trim()); error = null },
                label = { UiLabel("Backup resolver") }, singleLine = true, enabled = editable, modifier = Modifier.fillMaxWidth())
        }
        InfoCard(Modifier.fillMaxWidth()) {
            OptionRow("IMAP fallback", value.itomFallback, { value = value.copy(itomFallback = it); error = null }, enabled = editable)
            DNSNote(if (value.itomFallback) "If both fail, retry this lookup through IMAP. The next lookup starts direct."
                else "DNS stays outside IMAP and the exit server. If both resolvers fail, the lookup fails.")
        }
        LiveDNS(session)
        TextButton({ value = DNSSettings(); error = null }, enabled = editable) { UiLabel("Use defaults") }
        DNSNote("Your network can see direct DNS queries. Saving restarts an active connection.")
        error?.let { SmallNote(errorText(it), color = Red) }
        GradientButton("Save", {
            try { Validation.dns(value); onSave(value) }
            catch (e: DomainError) { error = e.code }
        }, enabled = editable, modifier = Modifier.fillMaxWidth())
    }
}

@Composable
private fun DNSNote(message: String) {
    Text(message, style = MaterialTheme.typography.bodySmall, color = Muted)
}

@Composable
internal fun LiveDNS(session: SessionSnapshot) {
    if (session.phase != Phase.CONNECTED) return
    val native = remember(session.transport) {
        runCatching { JSONObject(session.transport).optJSONObject("Native") }.getOrNull()
    } ?: return
    if (!native.has("DNSPrimaryWins")) return
    val fallback = native.optBoolean("DNSIMAPFallback")
    val mode = when {
        fallback -> "IMAP fallback active"
        native.optBoolean("DNSFallbackAllowed") -> "Direct · fallback armed"
        else -> "Direct only"
    }
    InfoCard(Modifier.fillMaxWidth()) {
        val failed = native.optLong("DNSLookupFailures")
        val invalid = native.optLong("DNSInvalidReplies")
        Text("DNS · $mode", style = MaterialTheme.typography.titleSmall, color = if (fallback) Yellow else Ink)
        Readings(Reading("Primary wins", native.optLong("DNSPrimaryWins").toString()),
            Reading("Backup wins", native.optLong("DNSBackupWins").toString()))
        Readings(Reading("Cache hits", native.optLong("DNSCacheHits").toString()),
            Reading("Mail retries", native.optLong("DNSFallbackAttempts").toString()))
        val empty = native.optLong("DNSNoData")
        val missing = native.optLong("DNSNameErrors")
        if (empty > 0 || missing > 0) {
            Readings(Reading("No record", empty.toString()), Reading("Name missing", missing.toString()))
        }
        if (failed > 0) {
            val a = native.optLong("DNSFailedA")
            val aaaa = native.optLong("DNSFailedAAAA")
            SmallNote("Failed lookups $failed · A $a · AAAA $aaaa", color = Yellow)
        }
        if (invalid > 0) SmallNote("Rejected replies $invalid")
    }
}
