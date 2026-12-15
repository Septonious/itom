package org.itom.client

import android.os.SystemClock
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.*
import kotlinx.serialization.json.*
import org.itom.domain.*
import java.util.UUID

private data class AdminField(val key: String, val label: String, val initial: String = "", val secret: Boolean = false, val multiline: Boolean = false, val required: Boolean = true, val choices: List<Pair<String, String>> = emptyList())
private data class AdminForm(val title: String, val fields: List<AdminField>, val messagePreview: String? = null, val submit: (Map<String, String>) -> Unit)
private data class AdminChange(val title: String, val detail: String, val request: JsonObject)
private enum class AdminSection(val label: String, val description: String, val glyph: Glyph) {
    OVERVIEW("Overview", "Status and traffic", Glyph.HOME),
    CLIENTS("Clients", "Access and invitations", Glyph.APPS),
    ACCOUNTS("Mail accounts", "Accounts and checks", Glyph.MAIL),
    MESSAGES("Client messages", "Server notices", Glyph.BELL),
    TRANSPORT("Transport", "Layout and limits", Glyph.NETWORK),
    DIAGNOSTICS("Diagnostics", "Full trace export", Glyph.CHART),
    SERVICE("Service", "Service control", Glyph.SETTINGS)
}

@Composable fun AdminScreen(backend: SessionBackend, session: SessionSnapshot, onMessage: (String) -> Unit) {
    val raw by backend.admin.collectAsStateWithLifecycle()
    val view = remember(raw) { AdminCodec.view(raw) }
    val status = view.status
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var section by rememberSaveable { mutableStateOf(AdminSection.OVERVIEW) }
    var sectionsOpen by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var form by remember { mutableStateOf<AdminForm?>(null) }
    var confirmation by remember { mutableStateOf<AdminChange?>(null) }
    var output by remember { mutableStateOf("") }
    var invitation by remember { mutableStateOf("") }
    var unlockKey by remember { mutableStateOf("") }
    var checkID by remember { mutableStateOf("") }
    val traces = (context.applicationContext as ItomApplication).graph.traces
    val currentExport by traces.status.collectAsStateWithLifecycle()
    val transfer = currentExport?.takeIf { it.generation == session.generation }
    var exportGeneration by rememberSaveable { mutableLongStateOf(-1L) }
    val pending = view.pending
    val trial = pending?.active == true
    val canChange = view.authorized && status?.watchdog_available == true && session.phase == Phase.CONNECTED && !trial && !busy
    fun request(operation: String, fields: JsonObjectBuilder.() -> Unit = {}) = buildJsonObject { put("operation", operation); fields() }
    suspend fun rpc(q: JsonObject): AdminReply {
        val reply = AdminCodec.reply(backend.adminCall(q.toString()))
        if (!reply.ok) throw DomainError(reply.error ?: "ADMIN_REQUEST_FAILED")
        return reply
    }
    fun call(q: JsonObject, done: (AdminReply) -> Unit = {}) {
        if (busy) return
        busy = true
        scope.launch {
            try { val result = rpc(q); done(result) }
            catch (e: CancellationException) { throw e }
            catch (e: DomainError) { onMessage(adminError(e.code)) }
            catch (_: Exception) { onMessage("Server connection interrupted. Check the change status before retrying.") }
            finally { busy = false }
        }
    }
    fun change(title: String, operation: String, detail: String = "The server will test this change and restore the previous configuration if this client cannot reconnect within 60 seconds.", fields: JsonObjectBuilder.() -> Unit = {}) {
        confirmation = AdminChange(title, detail, request(operation) { put("id", UUID.randomUUID().toString().replace("-", "")); put("revision", status?.revision.orEmpty()); fields() })
    }
    fun textForm(title: String, label: String, initial: String = "", secret: Boolean = false, submit: (String) -> Unit) {
        form = AdminForm(title, listOf(AdminField("value", label, initial, secret))) { submit(it.getValue("value")) }
    }
    val export = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/zip")) { uri ->
        if (uri != null && exportGeneration == session.generation) traces.start(uri, exportGeneration)
        exportGeneration = -1L
    }
    val saveInvitation = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("text/plain")) { uri ->
        val text = invitation
        val quick = Codec.isQuickInvitation(text)
        if (uri != null && text.isNotEmpty()) scope.launch {
            try {
                withContext(Dispatchers.IO) { context.contentResolver.openOutputStream(uri, "wt")?.use { it.write(text.toByteArray(Charsets.UTF_8)) } ?: throw DomainError("EXPORT_FAILED") }
                onMessage(if (quick) "Private one-tap link saved." else "Encrypted link saved. Send its unlock key separately.")
            } catch (e: CancellationException) { throw e } catch (_: Exception) { onMessage("Could not save the invitation.") }
        }
    }
    LaunchedEffect(section, session.generation) {
        while (isActive) {
            try { rpc(request("status")) } catch (e: CancellationException) { throw e } catch (_: Exception) { /* Keep the last verified snapshot while reconnecting. */ }
            delay(if (section == AdminSection.OVERVIEW) 3000 else 10000)
        }
    }
    LaunchedEffect(checkID, session.generation) {
        if (checkID.isEmpty()) return@LaunchedEffect
        while (isActive) {
            try {
                val result = rpc(request("check_status") { put("id", checkID) })
                output = result.text
                if (result.total == 1L) { checkID = ""; break }
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) { output = "Account checks interrupted. Reconnect to retry."; checkID = ""; break }
            delay(2000)
        }
    }
    Column(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            IconBadge(section.glyph)
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                UiLabel(section.label, style = MaterialTheme.typography.titleLarge)
                SmallNote(section.description)
            }
            Box {
                OutlinedButton(onClick = { sectionsOpen = true }) { UiLabel("Sections") }
                DropdownMenu(expanded = sectionsOpen, onDismissRequest = { sectionsOpen = false }) {
                    AdminSection.entries.forEach { item ->
                        DropdownMenuItem(text = { UiLabel(item.label, color = if (item == section) Blue else Ink) }, leadingIcon = { AppIcon(item.glyph, Modifier.size(20.dp), if (item == section) Blue else Muted) }, onClick = { sectionsOpen = false; section = item; output = "" })
                    }
                }
            }
        }
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 4.dp, bottom = 24.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
            if (trial) item {
                AdminTrialCard(pending, enabled = !busy && pending.owner == status?.current_uid, undo = { call(request("undo") { put("id", pending.id) }) })
            }
            if (pending != null && !pending.active) item {
                StatusLabel(when (pending.state) { "committed" -> "Change verified and saved"; "rolled_back" -> "Previous configuration restored"; else -> "Change canceled" }, if (pending.state == "committed") Green else Yellow)
            }
            if (status == null) item { InfoCard(Modifier.fillMaxWidth()) { UiLabel("Connecting to the server manager", style = MaterialTheme.typography.titleMedium); SmallNote("Keep the VPN connected. Admin access is verified by the server.") } }
            if (status != null) when (section) {
                AdminSection.OVERVIEW -> {
                    item { InfoCard(Modifier.fillMaxWidth(), accent = Green) { StatusLabel("Server administration", Green); UiLabel(status.provider, style = MaterialTheme.typography.headlineSmall); SmallNote("Service ${status.service}, ${status.accounts.size} accounts, ${status.users.size}/10 clients"); SmallNote(if (status.watchdog_available) "Automatic rollback protection is available." else "Changes require the installed Linux service and an independent rollback watchdog.") } }
                    item { Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) { AdminStat("Accounts", status.accounts.size.toString(), Modifier.weight(1f)); AdminStat("Clients", status.users.size.toString(), Modifier.weight(1f)) } }
                    status.traffic?.let { traffic -> item { AdminTraffic(traffic, status.users) } }
                    item { AdminHeading("Access & communication", "Manage who connects and what clients see.") }
                    item { AdminCategoryRow(AdminSection.CLIENTS, AdminSection.ACCOUNTS) { section = it } }
                    item { NavigationRow(Glyph.BELL, "Client messages", "Server notices and individual overrides") { section = AdminSection.MESSAGES } }
                    item { AdminHeading("System", "Observe the server and manage its configuration.") }
                    item { AdminCategoryRow(AdminSection.TRANSPORT, AdminSection.DIAGNOSTICS) { section = it } }
                    item { NavigationRow(Glyph.SETTINGS, "Service control", "Service state and protected recovery actions") { section = AdminSection.SERVICE } }
                    item { TextButton(onClick = { call(request("status")) }, enabled = !busy) { UiLabel("Refresh server status") } }
                }
                AdminSection.CLIENTS -> {
                    item { AdminHeading("Clients", "Client identities and mailbox journals are preserved when a registration is removed.") }
                    items(status.users, key = { it.id }) { user -> InfoCard(Modifier.fillMaxWidth()) {
                        Row(Modifier.fillMaxWidth()) { UiLabel("Client ${user.id}", Modifier.weight(1f), style = MaterialTheme.typography.titleMedium); StatusLabel(if (user.enabled) "ENABLED" else "DISABLED", if (user.enabled) Green else Muted) }
                        if (user.id == status.current_uid) SmallNote("This device")
                        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState())) {
                            TextButton(onClick = { textForm("Rename client", "New name", secret = true) { value -> change("Rename client ${user.id}", "client_rename") { put("uid", user.id); put("name", value) } } }, enabled = canChange) { UiLabel("Rename") }
                            TextButton(onClick = { change(if (user.enabled) "Disable client" else "Enable client", "client_enabled") { put("uid", user.id); put("enabled", !user.enabled) } }, enabled = canChange) { UiLabel(if (user.enabled) "Disable" else "Enable") }
                            TextButton(onClick = { change("Remove client ${user.id}", "client_remove") { put("uid", user.id) } }, enabled = canChange) { UiLabel("Remove", color = if (canChange) Red else Muted) }
                        }
                        SmallNote("Anyone with a one-tap link can read all mailbox credentials. Share it privately.")
                        fun exportProfile(quick: Boolean) {
                            call(request(if (quick) "profile_quick" else "profile") { put("uid", user.id) }) { reply ->
                                val valid = if (quick) Codec.isQuickInvitation(reply.text) && reply.unlock_key.isEmpty()
                                    else Codec.requiresInvitationKey(reply.text) && reply.unlock_key.isNotBlank()
                                demand(valid, "ADMIN_PROFILE_UNAVAILABLE")
                                form = AdminForm(if (quick) "Private one-tap link" else "Encrypted invitation", emptyList(), submit = {})
                                invitation = reply.text
                                unlockKey = reply.unlock_key
                            }
                        }
                        OutlinedButton(onClick = { exportProfile(true) }, enabled = !busy && user.enabled) { UiLabel("Export one-tap link") }
                        TextButton(onClick = { exportProfile(false) }, enabled = !busy && user.enabled) { UiLabel("Export with separate key") }
                    } }
                    item { GradientButton("Add client", { textForm("Add client", "Client name", secret = true) { value -> change("Add client", "client_add") { put("name", value) } } }, Modifier.fillMaxWidth(), enabled = canChange && status.users.size < 2, glyph = Glyph.PLUS) }
                }
                AdminSection.ACCOUNTS -> {
                    item { AdminHeading("Mail accounts", "Keep at least two accounts. Issue new encrypted invitations after changing credentials or membership.") }
                    items(status.accounts, key = { it.id }) { account -> InfoCard(Modifier.fillMaxWidth()) {
                        UiLabel("Mailbox ${account.id}", style = MaterialTheme.typography.titleMedium)
                        SmallNote("${account.id}, ${account.host}:${account.port}, ${if (account.tls == "tls") "TLS" else "STARTTLS"}")
                        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState())) {
                            TextButton(onClick = { call(request("check") { put("account_id", account.id) }) { checkID = it.id } }, enabled = !busy && checkID.isEmpty()) { UiLabel("Check") }
                            TextButton(onClick = { textForm("Change account password", "Application password", secret = true) { value -> change("Change account password", "account_password") { put("account_id", account.id); put("password", value) } } }, enabled = canChange) { UiLabel("Password") }
                            TextButton(onClick = { change("Remove account", "account_remove") { put("account_id", account.id) } }, enabled = canChange && status.accounts.size > 2) { UiLabel("Remove", color = if (canChange) Red else Muted) }
                        }
                    } }
                    item { InfoCard(Modifier.fillMaxWidth(), accent = Blue) {
                        UiLabel("Profile IMAP IP pin", style = MaterialTheme.typography.titleMedium)
                        SmallNote("Current: ${status.imap_dial_ip.ifBlank { "DNS" }}, All ${status.accounts.size} accounts on this server, TLS hostname unchanged")
                        SmallNote("A protected server restart tests the change. When the trial commits, this app updates the matching local server profile; other devices must reconnect or import a new invitation.")
                        OutlinedButton(onClick = {
                            form = AdminForm("IMAP IP (server profile)", listOf(AdminField("ip", "IPv4/IPv6; blank restores DNS", status.imap_dial_ip, required = false))) { fields ->
                                val ip = fields.getValue("ip").trim()
                                if (!Validation.validDialIP(ip)) onMessage("Enter a literal IPv4/IPv6 address or leave blank for DNS.")
                                else change("Pin IMAP IP for this server profile", "imap_pin") { put("dial_ip", ip) }
                            }
                        }, enabled = canChange) { UiLabel("Change server profile IP") }
                    } }
                    item { GradientButton("Add mail account", {
                        val first = status.accounts.firstOrNull()
                        form = AdminForm("Add mail account", listOf(AdminField("host", "IMAP hostname", first?.host ?: ""), AdminField("port", "Port", (first?.port ?: 993).toString()), AdminField("tls", "Connection security", first?.tls ?: "tls", choices = listOf("tls" to "TLS", "starttls" to "STARTTLS")), AdminField("username", "Username", secret = true), AdminField("password", "Application password", secret = true))) { fields ->
                            val port = fields.getValue("port").toIntOrNull()
                            if (port == null || port !in 1..65535 || fields["tls"] !in setOf("tls", "starttls")) onMessage("Enter a valid port and select tls or starttls.")
                            else change("Add mail account", "account_add") { put("mail", buildJsonObject { fields.forEach { (key, value) -> if (key == "port") put(key, port) else put(key, value) } }) }
                        }
                    }, Modifier.fillMaxWidth(), enabled = canChange && status.accounts.size < 20, glyph = Glyph.PLUS) }
                    item { OutlinedButton(onClick = { call(request("check")) { checkID = it.id } }, enabled = !busy && checkID.isEmpty(), modifier = Modifier.fillMaxWidth()) { UiLabel("Check all accounts") } }
                    if (output.isNotEmpty()) item { AdminOutput(output) }
                }
                AdminSection.MESSAGES -> {
                    item { AdminHeading("Client messages", "Only the selected client receives an individual override.") }
                    status.users.forEach { user ->
                        item(key = "message-" + user.id) {
                            AdminMessageCard("Client ${user.id}", user.message, "Clear to inherit the server notice",
                                canChange, status.global_message) { text ->
                                change("Update client message", "client_message", "Apply this change to client ${user.id}?") {
                                    put("uid", user.id)
                                    put("text", text)
                                }
                            }
                        }
                    }
                }
                AdminSection.DIAGNOSTICS -> {
                    item { AdminHeading("Full server trace", "Export the complete available trace with a state snapshot. No separate log viewer is needed.") }
                    item { GradientButton("Export full server trace", {
                        exportGeneration = session.generation
                        export.launch("ITOM_server_full_trace.zip")
                    }, Modifier.fillMaxWidth(), enabled = !busy && currentExport?.running != true, glyph = Glyph.DOWN) }
                    if (transfer != null) item {
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            SmallNote(transfer.message)
                            if (transfer.running) {
                                val step = transfer.progress
                                val fraction = step?.downloadFraction
                                if (step != null && fraction != null) {
                                    LinearProgressIndicator(progress = { fraction }, modifier = Modifier.fillMaxWidth())
                                    step.downloadLabel { bytes -> android.text.format.Formatter.formatShortFileSize(context, bytes) }?.let { SmallNote(it) }
                                } else {
                                    LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
                                }
                                SmallNote("You can leave this screen. Keep the VPN connected.")
                            }
                        }
                    }
                }
                AdminSection.TRANSPORT -> {
                    item { AdminHeading("Connection resources", "Changes restart the server with automatic rollback protection. Export a new invitation when changing client settings.") }
                    item { InfoCard(Modifier.fillMaxWidth()) { UiLabel("Transport resources", style = MaterialTheme.typography.titleMedium); val t = status.transport; SmallNote("${t.layout}, ${t.data_shards} DATA shards, ${t.account_sessions} account sessions, ${t.endpoint_connections} endpoint sockets"); OutlinedButton(onClick = {
                        form = AdminForm("Transport resources", listOf(AdminField("layout", "Mailbox layout", t.layout, choices = listOf("auto" to "Automatic", "mixed" to "Mixed", "split" to "Split")), AdminField("data_shards", "DATA shards", t.data_shards.toString(), choices = listOf("1" to "1", "2" to "2", "4" to "4")), AdminField("account_sessions", "Sessions per account: 2–128", t.account_sessions.toString()), AdminField("endpoint_connections", "Endpoint sockets: 2–4096", t.endpoint_connections.toString()), AdminField("login_parallelism", "Parallel logins: 1–32", t.login_parallelism.toString()))) { fields ->
                            val numbers = fields.filterKeys { it != "layout" }.mapValues { it.value.toIntOrNull() }
                            if (numbers.values.any { it == null }) onMessage("Enter whole numbers for resource limits.")
                            else change("Update transport resources", "transport") { put("transport", buildJsonObject { put("layout", fields.getValue("layout")); numbers.forEach { (key, value) -> put(key, requireNotNull(value)) } }) }
                        }
                    }, enabled = canChange) { UiLabel("Edit resources") } } }
                    item { InfoCard(Modifier.fillMaxWidth(), accent = Blue) {
                        UiLabel("IMAP routing", style = MaterialTheme.typography.titleMedium)
                        SmallNote("One IMAP TCP IP per server profile for all accounts. TLS continues to verify the original hostname.")
                        TextButton(onClick = { section = AdminSection.ACCOUNTS }) { UiLabel("Manage mail accounts") }
                    } }
                }
                AdminSection.SERVICE -> {
                    item { AdminHeading("Service control", "Disruptive changes restart the service. A stopped service automatically returns if this admin client cannot reconnect within 60 seconds.") }
                    item { InfoCard(Modifier.fillMaxWidth()) { UiLabel("itom.service", style = MaterialTheme.typography.titleMedium); StatusLabel(status.service.uppercase(), Green); Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState())) { listOf("Start" to "service_start", "Restart" to "service_restart", "Stop" to "service_stop").forEach { (label, operation) -> TextButton(onClick = { change("$label service", operation) }, enabled = canChange) { UiLabel(label, color = if (label == "Stop" && canChange) Red else Blue) } } } } }
                    item { OutlinedButton(onClick = { change("Reinstall current service", "service_install", "Reinstalls the already installed binary and service unit. The previous unit and configuration are retained during the rollback trial.") }, enabled = canChange, modifier = Modifier.fillMaxWidth()) { UiLabel("Reinstall current service") } }
                    item { SmallNote("Permanent mailbox purges, uninstall and journal migrations stay in the CLI. Initial setup and supplying a newer server binary also require local server access.") }
                }
            }
            if (busy) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        }
    }
    form?.let { dialog ->
        if (dialog.fields.isEmpty()) AlertDialog(onDismissRequest = { form = null; invitation = ""; unlockKey = "" }, title = { UiLabel(dialog.title) }, text = { Column(Modifier.heightIn(max = 400.dp).verticalScroll(rememberScrollState())) {
                if (unlockKey.isEmpty()) {
                    SmallNote("Anyone with this link can use the profile and read its credentials.")
                } else {
                    SmallNote("Send this unlock key separately. Only the encrypted link is saved.")
                    SelectionContainer { Text(unlockKey, fontFamily = FontFamily.Monospace) }
                    SmallNote("Encrypted link")
                }
                SelectionContainer { Text(invitation, fontFamily = FontFamily.Monospace, style = MaterialTheme.typography.bodySmall) } } }, confirmButton = { TextButton(onClick = { saveInvitation.launch("ITOM-invitation.txt") }) { UiLabel("Save link") } }, dismissButton = { TextButton(onClick = { form = null; invitation = ""; unlockKey = "" }) { UiLabel("Done") } })
        else AdminFormDialog(dialog, dismiss = { form = null }, submit = { values -> form = null; dialog.submit(values) })
    }
    confirmation?.let { change -> AlertDialog(onDismissRequest = { confirmation = null }, title = { UiLabel(change.title) }, text = { Text(change.detail) }, confirmButton = { TextButton(onClick = { confirmation = null; call(change.request) }, enabled = canChange) { UiLabel("Apply with rollback") } }, dismissButton = { TextButton(onClick = { confirmation = null }) { UiLabel("Cancel") } }) }
}

@Composable private fun AdminCategoryRow(first: AdminSection, second: AdminSection, onSelect: (AdminSection) -> Unit) {
    Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        listOf(first, second).forEach { item ->
            InfoCard(Modifier.weight(1f).fillMaxHeight(), accent = Blue, onClick = { onSelect(item) }) {
                AppIcon(item.glyph, Modifier.size(24.dp), Blue)
                UiLabel(item.label, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                SmallNote(item.description)
            }
        }
    }
}

@Composable private fun AdminHeading(title: String, subtitle: String) { Column(verticalArrangement = Arrangement.spacedBy(6.dp)) { UiLabel(title, style = MaterialTheme.typography.headlineSmall); SmallNote(subtitle) } }
@Composable private fun AdminStat(label: String, value: String, modifier: Modifier) { InfoCard(modifier) { SmallNote(label); UiLabel(value, style = MaterialTheme.typography.headlineSmall, color = Blue) } }
@Composable private fun AdminOutput(text: String) { InfoCard(Modifier.fillMaxWidth()) { SelectionContainer { Text(text.replace(" \u00b7 ", ", "), style = MaterialTheme.typography.bodySmall, fontFamily = FontFamily.Monospace, modifier = Modifier.heightIn(max = 360.dp).verticalScroll(rememberScrollState())) } } }
@Composable private fun AdminTraffic(traffic: JsonObject, users: List<AdminUser>) {
    InfoCard(Modifier.fillMaxWidth()) {
        UiLabel("Live client traffic", style = MaterialTheme.typography.titleMedium)
        var previous by remember { mutableStateOf<JsonObject?>(null) }
        val old=remember(traffic) { previous }
        SideEffect { previous=traffic }
        fun number(obj: JsonObject?,key: String):Long=(obj?.get(key) as? JsonPrimitive)?.longOrNull?:0
        val elapsed=number(traffic,"sampled_at_ms")-number(old,"sampled_at_ms")
        val sameInstance=traffic["instance"]==old?.get("instance") && elapsed>0
        val oldRows=(old?.get("users") as? JsonArray)?.mapNotNull { it as? JsonObject }.orEmpty()
        val rows = traffic["users"] as? JsonArray ?: traffic["Users"] as? JsonArray ?: JsonArray(emptyList())
        if (rows.isEmpty()) SmallNote("Traffic counters appear after the server accepts a client.")
        rows.forEach { item ->
            val row = item as? JsonObject ?: return@forEach
            fun value(vararg keys: String): String = keys.firstNotNullOfOrNull { (row[it] as? JsonPrimitive)?.contentOrNull }.orEmpty()
            val id = value("uid", "ID", "id")
            val up = value("upload_bytes", "Upload", "upload").toLongOrNull() ?: 0
            val down = value("download_bytes", "Download", "download").toLongOrNull() ?: 0
            UiLabel(if (users.any { it.id == id }) "Client $id" else "Unknown client", style = MaterialTheme.typography.labelLarge)
            val before=oldRows.firstOrNull { (it["uid"] as? JsonPrimitive)?.contentOrNull==id }
            val upRate=if(sameInstance && before!=null && up>=number(before,"upload_bytes")) "%.1f".format((up-number(before,"upload_bytes"))*8.0/elapsed/1000) else "—"
            val downRate=if(sameInstance && before!=null && down>=number(before,"download_bytes")) "%.1f".format((down-number(before,"download_bytes"))*8.0/elapsed/1000) else "—"
            SmallNote("↑ $upRate, ↓ $downRate Mbps")
            SmallNote("${value("tcp_sockets", "Sockets")} TCP, ↑ ${"%.1f".format(up / 1e6)} MB, ↓ ${"%.1f".format(down / 1e6)} MB")
        }
    }
}
@Composable private fun AdminTrialCard(pending: AdminPending, enabled: Boolean, undo: () -> Unit) {
    var elapsed by remember(pending) { mutableLongStateOf(0) }
    LaunchedEffect(pending) { val start = SystemClock.elapsedRealtime(); while (isActive) { elapsed = SystemClock.elapsedRealtime() - start; delay(1000) } }
    InfoCard(Modifier.fillMaxWidth(), accent = Yellow) {
        UiLabel(if (pending.state == "rolling_back") "Restoring previous configuration" else "Verifying connection", style = MaterialTheme.typography.titleMedium, color = Yellow)
        SmallNote("Keep ITOM connected. The change is kept after 60 seconds of verified two-way connectivity; 60 seconds without recovery triggers rollback.")
        SmallNote("Recovery lease: ${AdminCodec.trialSeconds(pending, elapsed)} s, ${pending.state.replace('_', ' ')}")
        if (pending.state != "rolling_back") TextButton(onClick = undo, enabled = enabled) { UiLabel("Revert now", color = Yellow) }
    }
}
@Composable private fun AdminMessageCard(title: String, original: String, hint: String, enabled: Boolean, fallback: String = "", save: (String) -> Unit) {
    var text by remember(original) { mutableStateOf(original) }
    InfoCard(Modifier.fillMaxWidth(), accent = Blue) {
        UiLabel(title, style = MaterialTheme.typography.titleMedium)
        OutlinedTextField(text, { text = it }, modifier = Modifier.fillMaxWidth(), label = { UiLabel("Message") }, placeholder = { UiLabel(hint) }, minLines = 2, maxLines = 5, isError = !AdminCodec.messageValid(text), enabled = enabled)
        SmallNote("Preview")
        Text(serverMessageText(text.ifEmpty { fallback }).let { if (it.text.isBlank()) androidx.compose.ui.text.AnnotatedString("No server message") else it })
        SmallNote("${text.toByteArray(Charsets.UTF_8).size}/2048 bytes, $hint")
        OutlinedButton(onClick = { save(text) }, enabled = enabled && AdminCodec.messageValid(text)) { UiLabel("Save message") }
    }
}
@Composable private fun AdminFormDialog(form: AdminForm, dismiss: () -> Unit, submit: (Map<String, String>) -> Unit) {
    val values = remember(form) { mutableStateMapOf<String, String>().apply { form.fields.forEach { put(it.key, it.initial) } } }
    AlertDialog(onDismissRequest = dismiss, title = { UiLabel(form.title) }, text = {
        Column(Modifier.heightIn(max = 440.dp).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            form.fields.forEach { field -> if (field.choices.isNotEmpty()) {
 SmallNote(field.label)
 Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) { field.choices.forEach { (key, label) -> FilterChip(values[field.key] == key, { values[field.key] = key }, label = { UiLabel(label) }) } }
 } else OutlinedTextField(values[field.key].orEmpty(), { value -> if (value.toByteArray(Charsets.UTF_8).size <= 4096) values[field.key] = value }, label = { UiLabel(field.label) }, modifier = Modifier.fillMaxWidth(), singleLine = !field.multiline, visualTransformation = if (field.secret) PasswordVisualTransformation() else VisualTransformation.None, keyboardOptions = KeyboardOptions(keyboardType = if (field.secret) KeyboardType.Password else KeyboardType.Text)) }
        }
    }, confirmButton = { TextButton(onClick = { submit(values.toMap()) }, enabled = form.fields.all { !it.required || values[it.key].orEmpty().isNotBlank() }) { UiLabel("Continue") } }, dismissButton = { TextButton(onClick = dismiss) { UiLabel("Cancel") } })
}
fun adminError(code: String) = when (code) {
    "ADMIN_ACCESS_DENIED" -> "This server has not granted admin access to this client."
    "ADMIN_CHANGE_PENDING" -> "Wait for the current connection trial to finish, or revert it."
    "ADMIN_WATCHDOG_UNAVAILABLE", "ADMIN_SERVICE_NOT_MANAGED", "ADMIN_SERVICE_NOT_INSTALLED" -> "Changes require the installed Linux service and a working rollback watchdog."
    "ADMIN_CHANGE_INVALID" -> "The server rejected these settings. Check the selected client, account and values."
    "ADMIN_CHANGE_CONFLICT" -> "The server state changed. Refresh before trying again."
    "ADMIN_CONNECTION_FAILED" -> "The admin connection is unavailable. Keep the VPN connected and check the change status before retrying."
    else -> "Server operation failed: $code"
}
