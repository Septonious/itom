package org.itom.client

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import org.itom.domain.*

@Composable fun DNSScreen(config: PublicConfig, busy: Boolean, onSave: (DNSSettings) -> Unit) {
    var value by remember(config.revision) { mutableStateOf(config.settings.dnsResolver) }
    var error by remember { mutableStateOf<String?>(null) }
    val editable = !busy && !config.loading
    PageColumn {
        InfoCard(Modifier.fillMaxWidth()) {
            UiLabel("DNS resolvers", style = MaterialTheme.typography.titleMedium)
            OptionRow("Resolve through VPN", value.viaTunnel, { value = value.copy(viaTunnel = it) }, enabled = editable)
            SmallNote(if (value.viaTunnel) "App DNS uses TCP through ITOM and the configured exit. The backup is tried if the first resolver fails."
                else "Direct DNS sends queries outside ITOM to both resolvers. The first answer wins.")
            OutlinedTextField(value.primary, { value = value.copy(primary = it.trim()); error = null },
                label = { UiLabel("Primary resolver") }, singleLine = true, enabled = editable, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(value.backup, { value = value.copy(backup = it.trim()); error = null },
                label = { UiLabel("Backup resolver") }, singleLine = true, enabled = editable, modifier = Modifier.fillMaxWidth())
        }
        InfoCard(Modifier.fillMaxWidth()) {
            if (!value.viaTunnel) {
            OptionRow("IMAP fallback", value.itomFallback, { value = value.copy(itomFallback = it); error = null }, enabled = editable)
            SmallNote(if (value.itomFallback) "If neither resolver answers, use IMAP DNS until you restart the VPN."
                else "DNS will fail if both direct resolvers are unreachable.")
            } else SmallNote("Use public IPv4 resolvers that support TCP port 53.")
        }
        TextButton({ value = DNSSettings(); error = null }, enabled = editable) { UiLabel("Use defaults") }
        SmallNote("Saving restarts an active connection. Domain routing rules remain in effect.")
        error?.let { SmallNote(errorText(it), color = Red) }
        GradientButton("Save", {
            try { Validation.dns(value); onSave(value) }
            catch (e: DomainError) { error = e.code }
        }, enabled = editable, modifier = Modifier.fillMaxWidth())
    }
}
