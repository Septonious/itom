package org.itom.client

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.flow.MutableStateFlow
import org.itom.domain.*

// Compiled only in the isolated review APK by prepare_review.py. No VPN,
// credentials, mailbox access, permissions, native runtime or vault.
class UiReviewActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge(statusBarStyle = SystemBarStyle.dark(android.graphics.Color.TRANSPARENT), navigationBarStyle = SystemBarStyle.dark(android.graphics.Color.TRANSPARENT))
        val requested = intent.getStringExtra("screen") ?: "home"
        setContent { ReviewScreen(requested) }
    }
}

private fun sampleProfile(id: String, name: String) = ServerProfile(profileId = id, name = name,
    serverId = "0123456789abcdef0123456789abcdef", userId = "12345678", providerId = "rambler",
    encryptionKeyRef = "preview_key", mailboxNamespace = "preview.user",
    accounts = (1..15).map { MailAccount("preview-$it", "Account $it", "mail.example.invalid", credentialRef = "preview_$it", providerId = "rambler") })

@Composable private fun ReviewScreen(requested: String) {
    var page by remember { mutableStateOf(when (requested) {
        "rules" -> Page.RULES; "profiles", "empty-profiles" -> Page.PROFILES; "settings" -> Page.SETTINGS; "networks" -> Page.NETWORKS
        "dns" -> Page.DNS; "chat", "chats" -> Page.MESSAGES; else -> Page.HOME
    }) }
    var config by remember { mutableStateOf(PublicConfig(profiles = if (requested == "empty-profiles") emptyList() else listOf(sampleProfile("one", "Personal server"), sampleProfile("two", "Backup server")), selectedProfileId = if (requested == "empty-profiles") null else "one", loading = false)) }
    var session by remember { mutableStateOf(SessionSnapshot(phase = if (requested == "off") Phase.OFF else Phase.CONNECTED,
        profileId = "one", metrics = if (requested == "off") Metrics() else Metrics(124_800_000L, 36_200_000L, 124, 19, 32, 60, NetworkKind.WIFI),
        history = if (requested == "off") emptyList() else (1..24).map { Sample((72_000_000 + (it % 7) * 6_400_000).toLong(), (20_000_000 + (it % 5) * 3_100_000).toLong()) },
        exitIdentities = mapOf("one" to ExitIdentity("192.0.2.17", "SE")))) }
    val backend = remember { object : SessionBackend {
        override val snapshot = MutableStateFlow(session)
        override val diagnostics = MutableStateFlow("{}")
        override val admin = MutableStateFlow("{}")
        override suspend fun adminCall(request: String) = "{}"
        override fun start(profile: ServerProfile, revision: Long) {}
        override fun stop() {}
    } }
    var selected by remember { mutableStateOf<String?>(if (requested == "chat") "admin" else null) }
    var draft by remember { mutableStateOf("") }
    var notice by remember { mutableStateOf<String?>(null) }
    val peers = listOf(ChatPeer("admin", "Server administrator"), ChatPeer("support", "Support"))
    val messages = listOf(ChatItem("one", "admin", "Welcome. The server is ready.", 1796659200000L, "", "", 0), ChatItem("two", "client", "Connection is working well, thanks!", 1796659260000L, "", "", 0), ChatItem("three", "admin", "Here is the configuration guide.", 1796659320000L, "setup-guide.pdf", "application/pdf", 248000))
    ItomTheme {
        ItomBackdrop {
            Scaffold(containerColor = Color.Transparent, contentColor = Ink, contentWindowInsets = WindowInsets.safeDrawing,
                topBar = { if (page != Page.MESSAGES) ItomTopBar(page, { page = if (page.root == "settings") Page.SETTINGS else Page.HOME }, session) { page = Page.MESSAGES } },
                bottomBar = { if (page in listOf(Page.HOME, Page.RULES, Page.SETTINGS, Page.PROFILES)) ItomBottomBar(page) { page = it } }) { padding ->
                Box(Modifier.fillMaxSize().padding(padding).consumeWindowInsets(padding)) {
                    when (page) {
                        Page.HOME -> HomeScreen(config, session, { session = session.copy(phase = if (session.phase == Phase.CONNECTED) Phase.OFF else Phase.CONNECTED) }, { page = Page.PROFILES })
                        Page.PROFILES -> ProfilesScreen(config, session, false, { config = config.copy(selectedProfileId = it) }, {}, {}, {}, { notice = it })
                        Page.RULES -> RulesScreen(config.settings.routing, config.settings.appRouting, false, {},
                            { config = config.copy(settings = config.settings.copy(routing = it)) },
                            { config = config.copy(settings = config.settings.copy(appRouting = config.settings.appRouting.copy(autoRussian = it))) }, {}, { notice = it }) { _, _ -> }
                        Page.SETTINGS -> SettingsScreen(backend, session, { notice = it }) { page = it }
                        Page.NETWORKS -> NetworkScreen(config, false) { config = config.copy(settings = config.settings.copy(networks = it)) }
                        Page.DNS -> DNSScreen(config, false) { page = Page.SETTINGS }
                        Page.MESSAGES -> ConversationLayout(peers, selected, if (selected == null) emptyList() else messages, false, true, false, true, draft, null, false, false,
                            { selected = it }, { selected = null }, { draft = it }, {}, {}, {}, {}, {}, { draft = "" })
                        else -> PageColumn { UiLabel(page.title) }
                    }
                }
            }
            notice?.let { text -> AlertDialog(onDismissRequest = { notice = null }, text = { Text(text) }, confirmButton = { TextButton(onClick = { notice = null }) { UiLabel("Close") } }) }
        }
    }
}
