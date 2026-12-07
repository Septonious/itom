package org.itom.client

import android.content.Context
import android.net.Uri
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.clickable
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.*
import org.itom.domain.*
import java.io.ByteArrayOutputStream

@OptIn(ExperimentalLayoutApi::class)
@Composable fun ProfilesScreen(config: PublicConfig, session: SessionSnapshot, busy: Boolean, onSelect: (String) -> Unit, onEdit: (String) -> Unit,
    onDelete: (String) -> Unit, onImport: () -> Unit, onMessage: (String) -> Unit) {
    var expanded by rememberSaveable { mutableStateOf<String?>(null) }
    var removing by remember { mutableStateOf<ServerProfile?>(null) }
    Column(Modifier.fillMaxSize().padding(horizontal = PageInset, vertical = 4.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        LazyColumn(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            if (config.profiles.isEmpty()) item {
                UiLabel("No profiles", style = MaterialTheme.typography.titleLarge)
                SmallNote("Import an invitation from your clipboard.")
            }
            items(config.profiles, key = { it.profileId }) { profile ->
                val active = profile.profileId == config.selectedProfileId
                val incomplete = profile.profileId in config.incompleteProfileIds
                TonalPanel(Modifier.fillMaxWidth(), accent = if (active) Blue else null, contentPadding = 8.dp) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        Row(Modifier.weight(1f).heightIn(min = 48.dp).clickable(enabled = !busy && !active) { onSelect(profile.profileId) },
                            horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
                            AppIcon(if (active) Glyph.CHECK else Glyph.SERVERS, Modifier.size(22.dp), if (active) Blue else Muted)
                            Column(Modifier.weight(1f)) {
                                UiLabel(profile.name, style = MaterialTheme.typography.titleMedium)
                                if (incomplete) StatusLabel("Setup required", Yellow) else ExitIdentityTitle(session.exitIdentities[profile.profileId])
                            }
                        }
                        GlyphButton(Glyph.SETTINGS, "Edit ${profile.name}", { onEdit(profile.profileId) }, enabled = !busy && !incomplete)
                        GlyphButton(if (expanded == profile.profileId) Glyph.CLOSE else Glyph.NEXT, "Profile details", { expanded = if (expanded == profile.profileId) null else profile.profileId })
                    }
                    if (expanded == profile.profileId) {
                        RowDivider()
                        SmallNote("Server ID: ${profile.serverId}")
                        SmallNote("User ID: ${profile.userId}")
                        SmallNote("Account limit: ${profile.effectiveMaximumAllocatedAccounts}")
                        if (incomplete) SmallNote("Import a complete invitation to restore this profile.")
                        TextButton(enabled = !busy, onClick = { removing = profile }) { UiLabel("Remove profile", color = Red) }
                    }
                }
            }
        }
        PrimaryButton("Import from clipboard", onImport, Modifier.fillMaxWidth(), !busy, Glyph.PLUS)
    }
    removing?.let { p -> AlertDialog(onDismissRequest = { removing = null }, title = { UiLabel("Remove profile?") }, text = { Text("Local settings and secrets for this profile will be removed. The server registration will remain.") },
        confirmButton = { TextButton(enabled = !busy, onClick = { onDelete(p.profileId); removing = null }) { UiLabel("Remove", color = Red) } }, dismissButton = { TextButton(onClick = { removing = null }) { UiLabel("Cancel") } }) }
}

internal suspend fun readBounded(context: Context, uri: Uri, limit: Int): ByteArray = withContext(Dispatchers.IO) {
    context.contentResolver.openInputStream(uri)?.use { input ->
        val buffer = ByteArray(8192); val out = ByteArrayOutputStream()
        while (true) { currentCoroutineContext().ensureActive(); val n = input.read(buffer); if (n < 0) break; demand(out.size() + n <= limit, "DOCUMENT_TOO_LARGE"); out.write(buffer, 0, n) }
        out.toByteArray()
    } ?: throw DomainError("FILE_UNAVAILABLE")
}
