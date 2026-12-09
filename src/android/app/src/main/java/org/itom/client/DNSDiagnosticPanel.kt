package org.itom.client

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import kotlinx.coroutines.*
import org.itom.domain.*
import org.itom.nativecore.mobile.DNSDiagnostic
import org.itom.nativecore.mobile.Mobile
import org.json.JSONObject
import java.util.Locale

@Composable fun DNSDiagnosticPanel(config: PublicConfig, session: SessionSnapshot, vault: VaultStore, onMessage: (String) -> Unit) {
    val context = LocalContext.current
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    val scope = rememberCoroutineScope()
    var job by remember { mutableStateOf<Job?>(null) }
    var raw by rememberSaveable(config.selectedProfileId) { mutableStateOf("{}") }
    val report = remember(raw) { runCatching { JSONObject(raw) }.getOrDefault(JSONObject()) }
    val running = job != null
    val ready = config.selected?.dnsTransport != null && !config.loading && session.phase == Phase.OFF && !session.vpnInterfaceUp
    val selected = config.selected
    val stages = report.optJSONArray("stages")
    val export = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/json")) { uri ->
        if (uri != null) {
            val result = raw
            scope.launch {
                try {
                    withContext(Dispatchers.IO) {
                        context.contentResolver.openOutputStream(uri, "wt")?.use { it.write(result.toByteArray(Charsets.UTF_8)) }
                            ?: throw IllegalStateException("EXPORT_FAILED")
                    }
                } catch (e: CancellationException) { throw e }
                catch (_: Exception) { onMessage("Could not export DNS test results.") }
            }
        }
    }
    LaunchedEffect(session.phase, session.vpnInterfaceUp, config.selectedProfileId, config.revision) {
        if (!ready) job?.cancel()
    }
    DisposableEffect(lifecycle) {
        val observer = LifecycleEventObserver { _, event -> if (event == Lifecycle.Event.ON_STOP) job?.cancel() }
        lifecycle.addObserver(observer)
        onDispose { lifecycle.removeObserver(observer); job?.cancel() }
    }
    InfoCard(Modifier.fillMaxWidth(), contentPadding = 12.dp) {
        UiLabel("DNS bandwidth test", style = MaterialTheme.typography.titleMedium)
        SmallNote("Synthetic traffic between this device and the selected ITOM server. No IMAP, VPN or external destination.")
        if (!ready && !running) SmallNote("Disconnect ITOM and select a DNS-enabled profile to run the test.")
        GradientButton(if (running) "Cancel DNS test" else "Run DNS test", onClick = {
            if (running) job?.cancel()
            else if (ready && selected != null) {
                raw = "{\"state\":\"discovering\"}"
                job = scope.launch {
                    var handle: DNSDiagnostic? = null
                    try {
                        val input = vault.dnsDiagnosticRuntime(selected.profileId, config.revision)
                        withContext(Dispatchers.IO) { handle = Mobile.startDNSDiagnostic(input) }
                        val active = requireNotNull(handle)
                        while (isActive) {
                            raw = withContext(Dispatchers.IO) { active.snapshot() }
                            val state = JSONObject(raw).optString("state")
                            if (state in setOf("complete", "failed", "cancelled")) break
                            delay(500)
                        }
                    } catch (e: CancellationException) {
                        raw = runCatching { JSONObject(raw).put("state", "cancelled").toString() }.getOrDefault("{}")
                        throw e
                    } catch (_: Exception) {
                        raw = runCatching { JSONObject(raw).put("state", "failed").put("error", "Could not start DNS test").toString() }.getOrDefault("{}")
                    } finally {
                        handle?.cancel()
                        job = null
                    }
                }
            }
        }, modifier = Modifier.fillMaxWidth(), enabled = running || ready)
        if (running || report.has("state")) {
            UiLabel(report.optString("state").replaceFirstChar { it.uppercase() })
            val stage = report.optString("stage").replace('_', ' ')
            if (running && stage.isNotEmpty()) SmallNote("$stage · ${report.optInt("stage_percent")}% · ${report.optInt("completed")}/${report.optInt("total")} stages")
            if (report.has("error")) SmallNote(report.optString("error"))
        }
        if (stages != null && stages.length() > 0) {
            SmallNote("Verified payload rate · probe median/P95 · actual wire QPS")
            for (i in 0 until stages.length()) {
                val s = stages.optJSONObject(i) ?: continue
                val direction = s.optString("direction")
                val percent = s.optInt("percent")
                val bps = when(direction) {
                    "upload" -> s.optLong("upload_bps")
                    "download" -> s.optLong("download_bps")
                    else -> 0L
                }
                val probeOK = s.optInt("probe_attempts") > s.optInt("probe_failures")
                val latency = if (probeOK) String.format(Locale.ROOT, "%.0f/%.0f ms", s.optDouble("median_rtt_ms"), s.optDouble("p95_rtt_ms")) else "—"
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    UiLabel(direction.replace("recovery_", "recovery ").replaceFirstChar { it.uppercase() } + if (percent > 0) " $percent%" else "", Modifier.weight(1.25f), style = MaterialTheme.typography.labelSmall)
                    UiLabel(if (percent > 0) Presentation.rate(bps) else "—", Modifier.weight(1f), style = MaterialTheme.typography.labelSmall)
                    UiLabel(latency, Modifier.weight(1.15f), color = if(s.optBoolean("latency_deteriorated")) Yellow else Ink, style = MaterialTheme.typography.labelSmall)
                    UiLabel(String.format(Locale.ROOT, "%.0f", s.optDouble("wire_qps")), Modifier.weight(.5f), style = MaterialTheme.typography.labelSmall)
                }
            }
            GradientButton("Export DNS test JSON", { export.launch("ITOM_DNS_test.json") }, modifier = Modifier.fillMaxWidth(), enabled = !running)
        }
    }
}
