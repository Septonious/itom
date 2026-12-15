package org.itom.client

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.*
import kotlinx.serialization.json.*
import org.itom.domain.*
import java.util.Locale

@Composable internal fun MailProviderCard(config: PublicConfig, session: SessionSnapshot, notify: (String) -> Unit) {
    val context = LocalContext.current
    val experiment = (context.applicationContext as ItomApplication).graph.mailProvider
    val progress by experiment.state.collectAsStateWithLifecycle()
    val scope = rememberCoroutineScope()
    val report = progress.report
    val export = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/json")) { uri ->
        val selected = experiment.takeExport()
        if (uri != null && selected != null) scope.launch {
            try {
                withContext(Dispatchers.IO) {
                    val stream = context.contentResolver.openOutputStream(uri, "wt") ?: error("No destination")
                    stream.bufferedWriter(Charsets.UTF_8).use { it.write(selected.export) }
                }
                notify("Mail provider report saved.")
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) { notify("Could not save the mail provider report.") }
        }
    }
    val selected = config.selected
    val disconnected = session.phase == Phase.OFF || session.phase == Phase.ERROR
    val available = !config.loading && config.error == null && selected != null &&
        selected.profileId !in config.incompleteProfileIds && disconnected
    InfoCard(Modifier.fillMaxWidth()) {
        SmallNote(when {
            !disconnected -> "Disconnect ITOM to test the mail provider."
            selected == null -> "Select a complete server profile to test its mail provider."
            selected.profileId in config.incompleteProfileIds -> "Complete the selected profile’s credentials to test its mail provider."
            else -> "Measures generated echo traffic through the selected profile. Allow up to 7 minutes and 32 MiB of payload each way, plus mail overhead. Settings stay unchanged."
        })
        if (!progress.busy) {
            GradientButton("Test mail provider", {
                if (!experiment.start()) notify("The profile or transport is busy. Wait for disconnect to finish.")
            }, Modifier.fillMaxWidth(), enabled = available, glyph = Glyph.MAIL)
        } else {
            UiLabel(if (progress.cancelling) "Cancelling…" else report?.let {
                val stage = when (it.safe["stage"]?.jsonPrimitive?.content) {
                    "PROFILE" -> "Validating profile"
                    "STORAGE" -> "Opening transport storage"
                    "DNS" -> "Resolving mail host"
                    "NOISE" -> "Securing test session"
                    "CONTROL_BOOTSTRAP", "GRANT" -> "Negotiating mail access"
                    "ROLE_ATTACH", "PEER_VERIFY", "PATH" -> "Verifying mail paths"
                    "matrix" -> "Measuring"
                    "finished" -> "Finishing"
                    else -> it.state.replaceFirstChar(Char::uppercase)
                }
                val done = it.safe["completed_cases"]?.jsonPrimitive?.intOrNull ?: 0
                val total = it.safe["total_cases"]?.jsonPrimitive?.intOrNull ?: 0
                if (total > 0) "$stage · $done / $total cases"
                else stage
            } ?: "Opening mail transport…")
            OutlinedButton(onClick = experiment::cancel, enabled = !progress.cancelling) { Text("Cancel test") }
        }
        progress.profileName?.let { name ->
            val previous = if (progress.profileId != selected?.profileId) " (previous selection)" else ""
            SmallNote("Test profile · $name · revision ${progress.revision}$previous")
        }
        progress.failure?.let { SmallNote(it) }
        if (!progress.busy && report != null) {
            val total = report.safe["completed_cases"]?.jsonPrimitive?.intOrNull ?: 0
            val failed = report.safe["failed_cases"]?.jsonPrimitive?.intOrNull ?: 0
            val skipped = report.safe["skipped_cases"]?.jsonPrimitive?.intOrNull ?: 0
            UiLabel("${report.state.replaceFirstChar(Char::uppercase)} · $total cases")
            if (failed > 0 || skipped > 0) SmallNote("$failed incomplete · $skipped skipped")
            report.safe["error"]?.jsonPrimitive?.content?.let { SmallNote(it.replace('_', ' ').replaceFirstChar(Char::uppercase)) }
            val latency = report.ranking("echo_p95_ms", false).firstOrNull()
            val speed = report.ranking("goodput_bps", true).firstOrNull()
            if (latency != null) SmallNote("Lowest echo p95 · ${caseParameters(latency)}\n" +
                "RTT ms · min ${providerMetric(latency, "echo_min_ms")} · median ${providerMetric(latency, "echo_p50_ms")} " +
                "· p95 ${providerMetric(latency, "echo_p95_ms")} · max ${providerMetric(latency, "echo_max_ms")}")
            if (speed != null) SmallNote("Highest verified goodput · ${providerMetric(speed, "goodput_bps", 1_000_000.0)} Mbps\n${caseParameters(speed)}")
            if (!report.comparable) SmallNote("No overall ranking. Measurements are available for the cases that ran.")
            var detailed by remember(report) { mutableStateOf(false) }
            val bySize = (report.safe["recommendations"] as? JsonArray).orEmpty()
            if (bySize.isNotEmpty()) {
                SmallNote("Per-size comparisons cover only payloads with all 12 settings verified.")
                TextButton(onClick = { detailed = !detailed }) { Text(if (detailed) "Hide settings by payload" else "Show settings by payload") }
                if (detailed) {
                    val cases = report.rows
                    for (entry in bySize) {
                        val row = entry.jsonObject
                        val low = row["latency_case_index"]?.jsonPrimitive?.intOrNull?.let(cases::getOrNull)
                        val high = row["goodput_case_index"]?.jsonPrimitive?.intOrNull?.let(cases::getOrNull)
                        if (low != null) SmallNote("Fastest transaction · ${providerMetric(low, "transaction_p95_ms")} ms p95\n${caseParameters(low)}")
                        if (high != null) SmallNote("Highest goodput · ${providerMetric(high, "goodput_bps", 1_000_000.0)} Mbps\n${caseParameters(high)}")
                    }
                }
            }
            SmallNote("Fresh and reused refer to echo streams within one authenticated mail session. Each worker pauses after a completed exchange when spacing is enabled.")
            SmallNote("Three rounds per worker. Each case has at most 12 samples, so p95 is its observed maximum. Echo goodput covers the return path. Provider counters can include overlapping work.")
            OutlinedButton(onClick = {
                experiment.selectExport(report)
                export.launch("ITOM_mail_provider.json")
            }) { Text("Save provider report") }
        }
    }
}

private fun providerMetric(row: JsonObject, key: String, divisor: Double = 1.0): String {
    val v = row[key]?.jsonPrimitive?.doubleOrNull ?: return "—"
    return String.format(Locale.ROOT, "%.2f", v / divisor)
}

private fun caseParameters(row: JsonObject): String {
    fun field(k: String) = row[k]?.jsonPrimitive?.content ?: "—"
    return "${field("payload_bytes")} B · ${field("spacing_ms")} ms spacing · ${field("parallelism")} parallel · ${field("connection")}"
}
