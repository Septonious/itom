package org.itom.client

import android.content.Intent
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.app.NotificationManagerCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.*
import kotlinx.serialization.json.*
import org.itom.domain.*

@Composable fun SettingsScreen(backend: SessionBackend, session: SessionSnapshot, onMessage: (String) -> Unit, navigate: (Page) -> Unit) {
    val raw by backend.admin.collectAsStateWithLifecycle()
    val admin = remember(raw) { AdminCodec.view(raw) }
    val canManage = admin.authorized && session.phase == Phase.CONNECTED
    var selected by remember { mutableIntStateOf(0) }
    LaunchedEffect(canManage) { if (!canManage) selected = 0 }
    Column(Modifier.fillMaxSize()) {
        if (canManage) PrimaryTabRow(selectedTabIndex = selected, containerColor = androidx.compose.ui.graphics.Color.Transparent) {
            Tab(selected = selected == 0, onClick = { selected = 0 }, text = { UiLabel("App settings") })
            Tab(selected = selected == 1, onClick = { selected = 1 }, text = { UiLabel("Server admin") })
        }
        if (selected == 1 && canManage) AdminScreen(backend, session, onMessage)
        else PageColumn {
            NavigationRow(Glyph.NETWORK, "VPN networks", "Kill switch, whitelist detection and UDP") { navigate(Page.NETWORKS) }
            NavigationRow(Glyph.NETWORK, "DNS", "Direct resolvers and fallback") { navigate(Page.DNS) }
            NavigationRow(Glyph.NETWORK, "SOCKS5", "Port and authentication") { navigate(Page.SOCKS) }
            NavigationRow(Glyph.BELL, "Notifications", "Permission and display") { navigate(Page.NOTIFICATION) }
            NavigationRow(Glyph.CHART, "Diagnostics", "Metrics and trace export") { navigate(Page.DIAGNOSTICS) }
            if (!canManage) SmallNote("Server administration appears here when the connected server grants this client admin access.")
        }
    }
}

@Composable fun NetworkScreen(config: PublicConfig, session: SessionSnapshot, busy: Boolean, onNetworksChanged: (NetworkPolicy) -> Unit) {
    val context = LocalContext.current
    var unavailable by remember { mutableStateOf(false) }
    PageColumn {
        SmallNote("VPN stops when you switch to an unselected network type. Select both to keep VPN active across Wi-Fi and mobile changes.")
        InfoCard(Modifier.fillMaxWidth()) {
            OptionRow("Wi-Fi", config.settings.networks.wifi, { onNetworksChanged(config.settings.networks.copy(wifi = it)) },
                enabled = !busy && !config.loading && (config.settings.networks.mobile || !config.settings.networks.wifi))
            OptionRow("Mobile", config.settings.networks.mobile, { onNetworksChanged(config.settings.networks.copy(mobile = it)) },
                enabled = !busy && !config.loading && (config.settings.networks.wifi || !config.settings.networks.mobile))
        }
        SmallNote("At least one network type must remain selected.")
        val policy = config.settings.networks
        InfoCard(Modifier.fillMaxWidth()) {
            OptionRow("Allow UDP", policy.allowUDP, { onNetworksChanged(policy.copy(allowUDP = it)) },
                enabled = !busy, subtitle = "Changes restart the connection. App DNS is configured separately.")
            OptionRow("Whitelist detection", policy.monitorNetwork, { onNetworksChanged(policy.copy(monitorNetwork = it)) },
                enabled = !busy, subtitle = "Uses Android validation and existing exit replies. No test traffic.")
            if (session.phase == Phase.CONNECTED && policy.monitorNetwork) SmallNote(session.metrics.evidence.label)
            SmallNote("A working exit on an unvalidated network can indicate a whitelist or a blocked Android check.")
        }
        InfoCard(Modifier.fillMaxWidth()) {
            UiLabel("Android kill switch", style = MaterialTheme.typography.titleMedium)
            SmallNote(if (session.phase == Phase.CONNECTED) session.metrics.protectionLabel()
                else "Connect to check the current system setting.")
            SmallNote("In Android VPN settings, open ITOM RC4 and enable Always-on VPN and Block connections without VPN. Android may block excluded apps. Direct rules are intentional exceptions while connected.")
            GradientButton("Open VPN settings", {
                unavailable = runCatching { context.startActivity(Intent(Settings.ACTION_VPN_SETTINGS)) }.isFailure
            })
            if (unavailable) SmallNote("Open VPN from Android network settings.", color = Red)
        }
    }
}

@Composable fun NotificationScreen() {
    val context = LocalContext.current
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    var enabled by remember(context) { mutableStateOf(NotificationManagerCompat.from(context).areNotificationsEnabled()) }
    DisposableEffect(context, lifecycle) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) enabled = NotificationManagerCompat.from(context).areNotificationsEnabled()
        }
        lifecycle.addObserver(observer)
        onDispose { lifecycle.removeObserver(observer) }
    }
    PageColumn {
        InfoCard(Modifier.fillMaxWidth()) {
            UiLabel("ITOM notifications", style = MaterialTheme.typography.titleMedium)
            UiLabel(if (enabled) "Notifications are allowed" else "Notifications are disabled in Android")
            SmallNote("The VPN notification shows current speeds and RTT.")
        }
        NavigationRow(Glyph.BELL, "Android settings", "Permission and notification display") { context.startActivity(Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)) }
    }
}

@Composable fun DiagnosticsScreen(config: PublicConfig, session: SessionSnapshot, vault: VaultStore, diagnostics: String, onDiagnosticsChanged: (Boolean) -> Unit, onMessage: (String) -> Unit) {
    val context = LocalContext.current; val scope = rememberCoroutineScope()
    val observation = remember(diagnostics, session) { TransportDiagnostics.withLiveSample(diagnostics, session) }
    fun currentReport(): String {
        return Codec.json.encodeToString(JsonObject.serializer(), buildJsonObject {
                put("schema_version", 5); put("build", BuildConfig.VERSION_NAME); put("ui_baseline", BuildConfig.UI_BASELINE)
                put("android_api", Build.VERSION.SDK_INT); put("phase", session.phase.name); put("generation", session.generation)
                put("configuration_revision", config.revision); put("profile_count", config.profiles.size)
                put("vpn_interface_up", session.vpnInterfaceUp); put("down_bps", session.metrics.downBps); put("up_bps", session.metrics.upBps)
                put("rtt_ms", session.metrics.rttMs?.let(::JsonPrimitive) ?: JsonNull)
                put("tcp", session.metrics.tcp); put("active_lines", session.metrics.activeLines); put("total_lines", session.metrics.totalLines)
                put("error_code", session.error?.let(::JsonPrimitive) ?: JsonNull)
                put("transport", runCatching { Codec.json.parseToJsonElement(observation) }.getOrDefault(JsonObject(emptyMap())))
            })
    }
    var zipGeneration by remember { mutableStateOf<Long?>(null) }
    var zipEpoch by remember { mutableStateOf<String?>(null) }
    val exportZip = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/zip")) { uri ->
        val selected = zipGeneration
        val epoch = zipEpoch
        zipGeneration = null
        zipEpoch = null
        if (uri != null && selected != null) scope.launch {
            try {
                require(selected == session.generation && session.phase == Phase.CONNECTED)
                val profile = if (epoch != null) requireNotNull(session.profileId) else null
                val text = currentReport()
                withContext(Dispatchers.IO) {
                    context.contentResolver.openOutputStream(uri, "wt")?.use { output ->
                        exportTransportTrace(context.noBackupFilesDir, profile, text, output, epoch)
                    } ?: throw DomainError("EXPORT_FAILED")
                }
            } catch (e: CancellationException) { throw e } catch (_: Exception) { onMessage("Could not save the archive.") }
        }
    }
    PageColumn {
        InfoCard(Modifier.fillMaxWidth()) {
            OptionRow("Logs and tracing", config.settings.diagnosticsEnabled, onDiagnosticsChanged,
                subtitle = if (config.settings.diagnosticsEnabled) "Last 5 minutes · clears on disconnect" else "Tracing off")
        }
        val dnsConfigured = false
        StatusLabel(phaseName(session.phase), phaseColor(session.phase))
        LiveLatencyPanel(session, dnsConfigured)
        val view = remember(observation) { TransportDiagnostics.parse(observation) }
        val assignedLines = remember(observation) { view.assignedLines }
        if (assignedLines.isNotEmpty()) {
            SmallNote("TCP connections: ${view.root.field("TCP") ?: "—"}, Tunnel streams: ${view.root.field("TransportStreams") ?: "—"}")
            SmallNote("Streams using an account can overlap and include opening or closing streams. Account speeds include transport overhead and duplicate deliveries.")
        }
        if (assignedLines.isEmpty() && (!dnsConfigured || session.metrics.imapConfigured)) SmallNote("Account metrics appear when you connect.")
        FieldMeasurements(session)
        LiveDNS(session)
        assignedLines.forEach { line -> TransportLine(config, session, line) }
        // The export button already identifies the archive; no duplicate subtitle.
        GradientButton("Export full diagnostics", onClick = {
            scope.launch {
                val profile = session.profileId ?: return@launch
                val epoch = withContext(Dispatchers.IO) {
                    runCatching { traceEpoch(context.noBackupFilesDir, profile) }.getOrNull()
                }
                if (config.settings.diagnosticsEnabled && epoch == null) {
                    onMessage("No active trace available.")
                    return@launch
                }
                zipGeneration = session.generation
                zipEpoch = epoch
                exportZip.launch("ITOM_diagnostics_full.zip")
            }
        }, modifier = Modifier.fillMaxWidth(), enabled = !config.loading && session.phase == Phase.CONNECTED, glyph = Glyph.DOWN)
        SmallNote("Export while connected. Stopping or restarting clears the trace.")
    }
}
