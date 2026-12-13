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
            DNSNote(if (value.backup.isBlank()) "Uncached queries go directly to the primary resolver."
                else "Uncached queries go directly to both resolvers at once. The first valid answer wins. If one reports no result, the other has until the 250 ms deadline to answer.")
            OutlinedTextField(value.primary, { value = value.copy(primary = it.trim()); error = null },
                label = { UiLabel("Primary resolver") }, singleLine = true, enabled = editable, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(value.backup, { value = value.copy(backup = it.trim()); error = null },
                label = { UiLabel("Backup resolver") }, singleLine = true, enabled = editable, modifier = Modifier.fillMaxWidth())
        }
        InfoCard(Modifier.fillMaxWidth()) {
            OptionRow("IMAP fallback", value.itomFallback, { value = value.copy(itomFallback = it); error = null }, enabled = editable)
            DNSNote(if (value.itomFallback) "If both resolvers fail, DNS switches to IMAP for the rest of this connection."
                else "DNS stays outside IMAP and the exit server. If both resolvers fail, the lookup fails.")
        }
        LiveDNS(session)
        TextButton({ value = DNSSettings(); error = null }, enabled = editable) { UiLabel("Use defaults") }
        DNSNote("Applies to standard DNS from VPN apps and local SOCKS5. Direct DNS is unencrypted and visible to your network. Saving restarts an active connection.")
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
        Text("Live DNS · $mode", color = if (fallback) Yellow else Green)
        DNSNote("Direct replies used · Primary ${native.optLong("DNSPrimaryWins")} · Backup ${native.optLong("DNSBackupWins")}")
        DNSNote("Rejected ${native.optLong("DNSInvalidReplies")}   Failed lookups ${native.optLong("DNSLookupFailures")}")
    }
}
